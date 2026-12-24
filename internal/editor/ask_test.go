package editor

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/lsp"
)

// answer sets what the test server says to a method.
func answer(s *server, method, json_ string) {
	s.client.Notify("test/answers", map[string]any{method: json.RawMessage(json_)})
}

// rng is a range in one line.
func rng(line, from, to int) string {
	return fmt.Sprintf(`{"start":{"line":%d,"character":%d},"end":{"line":%[1]d,"character":%[3]d}}`, line, from, to)
}

func loc(t *testing.T, file string, line, from, to int) string {
	t.Helper()
	path, err := filepath.Abs(file)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf(`{"uri":%q,"range":%s}`, lsp.URI(path), rng(line, from, to))
}

// asked types keys, and takes messages until the answer is there.
func asked(t *testing.T, e *Editor, keys string) {
	t.Helper()
	feed(t, e, keys)
	until(t, e, "answered", func() bool { return e.asking.cancel == nil })
}

func wantAt(t *testing.T, e *Editor, want string) {
	t.Helper()
	if got := whereIs(e); got != want {
		msg, _ := e.Status()
		t.Errorf("it is at %s, want %s (%s)", got, want, msg)
	}
}

// whereIs returns the file, line and byte that the cursor is at, from 1.
func whereIs(e *Editor) string {
	t, at := e.view.doc.text, e.cursor(e.view)
	line := t.Line(at)
	return fmt.Sprintf("%s:%d:%d", e.view.doc.Name(), line+1, at-t.LineStart(line)+1)
}

func TestGoto(t *testing.T) {
	for _, modes := range [][]string{nil, {"utf8"}} {
		project(t, "go.mod=", "a.go=one\ntwo\n🙂 three\n", "b.go=b\n🙂 bee\n")
		e := withServers(t, testServer(modes...))
		e.Resize(100, 30)
		feed(t, e, ":open a.go<ret>gd")
		wantError(t, e, "test is still starting")
		until(t, e, "ready", allReady(e))
		s := e.view.doc.servers[0]
		smile := 2 // in UTF-16
		if modes != nil {
			smile = 4
		}

		asked(t, e, "jgd")
		if msg, isErr := e.Status(); isErr || msg != "there is no definition" {
			t.Errorf("it says %q", msg)
		}
		answer(s, "textDocument/definition", loc(t, "b.go", 1, smile+1, smile+4))
		asked(t, e, "jllgd")
		wantAt(t, e, "b.go:2:6")
		var params map[string]struct{ Position lsp.Position }
		ask(t, s, "test/asked", nil, &params)
		if got := params["textDocument/definition"].Position; got != (lsp.Position{Line: 2, Character: smile + 1}) {
			t.Errorf("it was asked about %+v", got)
		}
		feed(t, e, "<C-o>")
		wantAt(t, e, "a.go:3:6")

		// In the same file it is a jump too, and an open file is as it is now.
		answer(s, "textDocument/definition", "["+loc(t, "a.go", 1, 0, 3)+"]")
		asked(t, e, "gd")
		wantAt(t, e, "a.go:2:1")
		feed(t, e, "<C-o>")
		wantAt(t, e, "a.go:3:6")

		// The next key means that nobody waits.
		feed(t, e, "gdh")
		var none any
		ask(t, s, "test/doc", map[string]any{}, &none)
		for len(e.messages) > 0 {
			e.Handle(<-e.messages)
		}
		wantAt(t, e, "a.go:3:5")

		answer(s, "textDocument/definition", `"error"`)
		asked(t, e, "gd")
		wantError(t, e, "test: something is wrong")
		feed(t, e, "gi")
		wantError(t, e, "test has no implementation")
		feed(t, e, "gD")
		wantError(t, e, "test has no declaration")
		answer(s, "textDocument/definition", loc(t, "gone.go", 1, 0, 3))
		asked(t, e, "gd")
		wantError(t, e, "gone.go")

		// A macro goes on from where the answer leads.
		answer(s, "textDocument/definition", loc(t, "b.go", 0, 0, 1))
		asked(t, e, "gg,Qgd")
		feed(t, e, "ixy<esc>Qu:open a.go<ret>q")
		if got := e.view.doc.text.String(); e.view.doc.Name() != "b.go" || !strings.HasPrefix(got, "xyb\n") {
			t.Errorf("after the macro %s has %q", e.view.doc.Name(), got)
		}
	}
}

func TestReferences(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n\ttwo\nthree\n", "b.go=b\nbee\n")
	if err := os.Symlink("a.go", "link.go"); err != nil {
		t.Fatal(err)
	}
	e := withServers(t, testServer())
	e.Resize(120, 30)
	feed(t, e, ":open a.go<ret>ggOnew<esc>") // moved by what is not written
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	answer(s, "textDocument/references", "["+strings.Join([]string{loc(t, "b.go", 1, 0, 3), loc(t, "a.go", 2, 1, 4), loc(t, "link.go", 2, 1, 4)}, ",")+"]")
	asked(t, e, "gr")
	p := e.Picker()
	if p == nil {
		t.Fatal("there is no picker")
	}
	rows, _ := p.Rows()
	if len(rows) != 2 || rows[0].Item != "a.go:3  two" || rows[1].Item != "b.go:2  bee" {
		t.Errorf("the references are %+v", rows)
	}
	feed(t, e, "bee<ret>")
	wantAt(t, e, "b.go:2:1")
	asked(t, e, "gr")
	feed(t, e, "two<C-v>")
	wantAt(t, e, "a.go:3:2")
	if len(e.views) != 2 || len(e.docs) != 3 { // and the one from the test itself
		t.Errorf("there are %d views of %d documents", len(e.views), len(e.docs))
	}
}

func TestSymbols(t *testing.T) {
	project(t, "go.mod=", "a.go=one two\nthree\n", "b.go=b\nbee\n")
	e := withServers(t, testServer())
	e.Resize(120, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	asked(t, e, "<space>s")
	if msg, _ := e.Status(); msg != "there are no symbols" {
		t.Errorf("it says %q", msg)
	}
	sym := func(name string, line, from, to int, more string) string {
		return fmt.Sprintf(`{"name":%q,"kind":12,"detail":"func()","range":%s,"selectionRange":%[3]s%s}`, name, rng(line, from, to), rng(line, from, to), more)
	}
	answer(s, "textDocument/documentSymbol", "["+sym("one", 0, 0, 7, `,"children":[`+sym("two", 0, 4, 7, "")+"]")+","+sym("three", 1, 0, 5, "")+"]")
	asked(t, e, "ge<space>s")
	rows, chosen := e.Picker().Rows()
	if len(rows) != 3 || rows[1].Graph != "  " || rows[1].Detail != "function" || chosen != 2 {
		t.Errorf("the symbols are %+v, with %d chosen", rows, chosen)
	}
	feed(t, e, "tw<ret>")
	wantAt(t, e, "a.go:1:5")

	answer(s, "workspace/symbol", `[{"name":"T.Bee","kind":6,"location":`+loc(t, "b.go", 1, 0, 3)+`},{"name":"A","kind":6,"location":`+loc(t, "a.go", 0, 0, 3)+`},{"name":"ȺȺȺȺBee","kind":6,"location":`+loc(t, "a.go", 0, 4, 7)+`}]`)
	feed(t, e, "<space>Sbe")
	until(t, e, "found", func() bool { return !e.picker.loading })
	rows, _ = e.Picker().Rows()
	if len(rows) != 3 || rows[0].Item != "T.Bee" || rows[0].Detail != "method  b.go:2" || fmt.Sprint(rows[0].Places) != "[2 3]" || len(rows[1].Places) != 0 ||
		fmt.Sprint(rows[2].Places) != "[8 9]" { // the lower case of its first letters is longer
		t.Errorf("the symbols are %+v", rows)
	}
	feed(t, e, "<ret>")
	wantAt(t, e, "b.go:2:1")
	answer(s, "workspace/symbol", `"error"`)
	feed(t, e, "<space>S")
	until(t, e, "found", func() bool { return !e.picker.loading })
	if e.Picker().Note() != "test: something is wrong" {
		t.Errorf("the note is %q", e.Picker().Note())
	}
	feed(t, e, "<esc>:open c.txt<ret>gd")
	wantError(t, e, "there is no language server for this")
}

func TestHover(t *testing.T) {
	project(t, "go.mod=", "a.go=one\ntwo\n"+strings.Repeat("\n", 40))
	e := withServers(t, testServer())
	e.Resize(60, 20)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	asked(t, e, "<space>k")
	if msg, _ := e.Status(); e.Hover() != nil || msg != "there is nothing to say about this" {
		t.Errorf("it says %q", msg)
	}
	answer(s, "textDocument/hover", `{"contents":`+fmt.Sprintf("%q", strings.Repeat("a line\n\n", 30))+`}`)
	asked(t, e, "j<space>k")
	h := e.Hover()
	if h == nil || h.Y != 2 || h.H != 10 {
		t.Fatal("it is not there, or not below the cursor")
	}
	feed(t, e, "<C-d>")
	if from, to, all := h.Place(); from != 5 || to != 12 || all != 59 {
		t.Errorf("it shows %d to %d of %d", from, to, all)
	}
	feed(t, e, "<C-d><C-d><C-d><C-d><C-d><C-d><C-d><C-d><C-d><C-d><C-d><C-d><C-d><C-d><C-d>")
	if _, to, all := h.Place(); to != all {
		t.Errorf("it ends at %d of %d", to, all)
	}
	feed(t, e, "<C-u>")
	wantAt(t, e, "a.go:2:1")
	feed(t, e, "<esc>")
	if e.Hover() != nil {
		t.Error("esc leaves it")
	}
	asked(t, e, "<space>k")
	feed(t, e, "k")
	wantAt(t, e, "a.go:1:1")
	if e.Hover() != nil {
		t.Error("a key leaves it")
	}
	asked(t, e, "15jzb<space>k")
	if h, row := e.Hover(), e.view.doc.text.Line(e.cursor(e.view))-e.view.top+e.view.Y; h.Y+h.H != row {
		t.Errorf("at row %d it goes from %d for %d", row, h.Y, h.H)
	}
}

func TestHoverBlocks(t *testing.T) {
	show := func(said lsp.Hover, width int) string {
		h := &Hover{blocks: hoverBlocks(said)}
		e := &Editor{w: width + 4, h: 200, hover: h, view: &View{doc: newDocument()}}
		e.placeHover()
		var out []string
		for _, l := range h.Lines() {
			s := ""
			switch {
			case l.Rule:
				s = "---"
			case l.Code != nil:
				s = "|" + l.Code.text.Text(l.From, l.To)
			}
			for _, sp := range l.Spans {
				if scope := sp.Scope[strings.LastIndexByte(sp.Scope, '.')+1:]; scope != "" {
					s += "<" + scope + ":" + sp.Text + ">"
				} else {
					s += sp.Text
				}
			}
			if l.width() > width {
				t.Errorf("%q is wider than %d", s, width)
			}
			out = append(out, s)
		}
		return strings.Join(out, "\n")
	}
	for _, c := range []struct {
		in    string
		width int
		want  string
	}{
		{"```go\nfunc a()\n```\n\n---\n\nA *b* and\nc.\n\n---\n\n[`x` on y](https://z)\n\n---\n", 40, "|func a()\n---\nA <italic:b> and c.\n---\n<inline:x><text: on y>"},
		{"T is a \\*thing\\*, see [fmt.P](file:///a#1).\n\n\tcode  here\n\nend", 60, "T is a *thing*, see <text:fmt.P>.\n\n|code  here\n\nend"},
		{"snake_case_name 2 * 3 * 4 a_b_ &lt;T&gt; **bold *x***", 60, "snake_case_name 2 * 3 * 4 a_b_ <T> <bold:bold *x>*"},
		{"# Head\n- one two three\n- four\n\nx  \ny", 10, "<heading:Head>\n\n• one two\n  three\n• four\n\nx\ny"},
		{"one two three", 7, "one two\nthree"},
		{"abcdefghij kl", 4, "abcd\nefgh\nij\nkl"},
		{"```sv\nabcdefgh\n\n```", 5, "|abcde\n|fgh"},
		{"```go\nunclosed", 20, "|unclosed"},
		{"🙂🙂🙂", 4, "🙂🙂\n🙂"},
		{"a [b] `c", 20, "a [b] `c"},
		{"[![i](a)](b) [c] (d) [e](f) \\[g](h) ``i` [j](k", 80, "<text:!i> [c] (d) <text:e> [g](h) ``i` [j](k"},
	} {
		if got := show(lsp.Hover{Text: c.in}, c.width); got != c.want {
			t.Errorf("%q gives\n%s\nwant\n%s", c.in, got, c.want)
		}
	}
	if got := show(lsp.Hover{Text: "a *b*\n  c\n", Plain: true}, 40); got != "a *b*\n  c" {
		t.Errorf("plain text gives %q", got)
	}
}

// Whatever the text beside the menu is, it takes no longer for each byte the more there are.
func TestLongHover(t *testing.T) {
	for _, piece := range []string{"[", "`", "*", "_", "[a](", "[](", "**a ", "_a ", "`a ``b ", "](b)"} {
		began := time.Now()
		hoverBlocks(lsp.Hover{Text: strings.Repeat(piece, 300_000/len(piece))})
		if d := time.Since(began); d > 10*time.Second {
			t.Errorf("300 kB of %s take %v", piece, d)
		}
	}
	nested := strings.Repeat("[", 50_000) + "a" + strings.Repeat("](b)", 50_000)
	began := time.Now()
	hoverBlocks(lsp.Hover{Text: nested})
	if d := time.Since(began); d > 10*time.Second {
		t.Errorf("links in links take %v", d)
	}
}

func FuzzHoverBlocks(f *testing.F) {
	f.Add("```go\nx\n```\n\n---\n- a *b* [c](d) `e` \\*\n# f", 10)
	f.Add("[[(`]`)\\", 1)
	f.Fuzz(func(t *testing.T, s string, width int) {
		e := &Editor{w: max(min(width, 200), 1), h: 20, hover: &Hover{blocks: hoverBlocks(lsp.Hover{Text: s})}, view: &View{doc: newDocument()}}
		e.placeHover()
	})
}

// TestRealAnswers asks gopls and sigils, and goes where they say.
func TestRealAnswers(t *testing.T) {
	has := func(t *testing.T, name string) {
		if _, err := exec.LookPath(name); err != nil || testing.Short() {
			t.Skip("not installed, or the test is to be short")
		}
	}
	hovered := func(e *Editor) (out string) {
		if e.Hover() == nil {
			return ""
		}
		for _, l := range e.Hover().lines {
			if l.Code != nil {
				out += l.Code.text.Text(l.From, l.To) + "\n"
			}
		}
		return out
	}
	t.Run("gopls", func(t *testing.T) {
		has(t, "gopls")
		project(t, "go.mod=module x\n\ngo 1.26\n", "a.go=package x\n\nimport \"fmt\"\n\nfunc a() {\n\t/* 🙂 */ fmt.Println(b())\n}\n", "b.go=package x\n\nfunc b() int { return 1 }\n")
		e := withServers(t, lsp.Server{Name: "gopls", Command: []string{"gopls"}, Languages: []string{"go"}, Roots: []string{"go.mod"}})
		e.Resize(100, 30)
		feed(t, e, ":open a.go<ret>")
		until(t, e, "ready", allReady(e))
		asked(t, e, "6Gglhh<space>k")
		if got := hovered(e); !strings.Contains(got, "func b() int") {
			msg, _ := e.Status()
			t.Errorf("it says %q, %s", got, msg)
		}
		asked(t, e, "gd")
		wantAt(t, e, "b.go:3:6")
		asked(t, e, "gr")
		if e.Picker() == nil || len(e.Picker().items) != 2 {
			t.Error("there are not two references")
		}
		feed(t, e, "<esc><C-o>")
		wantAt(t, e, "a.go:6:26")
		asked(t, e, "bbbgd")
		if d := e.view.doc; filepath.Base(d.path) != "print.go" || len(e.servers.running) != 1 || len(d.servers) != 1 {
			t.Errorf("it is in %s, with %d servers", d.path, len(e.servers.running))
		}
		asked(t, e, "<space>k") // it answers about that file too
		if got := hovered(e); !strings.Contains(got, "func Println") {
			t.Errorf("in the library it says %q", got)
		}
	})
	t.Run("sigils", func(t *testing.T) {
		has(t, "sigils")
		project(t, ".sigils.yaml=filelists: [f.f]\n", "f.f=a.sv\nb.sv\n", "a.sv=module one(input logic a_i);\nendmodule\n", "b.sv=module two;\n  logic x;\n  one u_one(.a_i(x));\nendmodule\n")
		e := withServers(t, lsp.Server{Name: "sigils", Command: []string{"sigils"}, Languages: []string{"systemverilog"}, Roots: []string{".sigils.yaml"}})
		e.Resize(100, 30)
		feed(t, e, ":open b.sv<ret>3Ggs")
		until(t, e, "ready", allReady(e))
		until(t, e, "indexed", func() bool { asked(t, e, "<space>k"); return hovered(e) != "" })
		if got := hovered(e); !strings.Contains(got, "module one") {
			t.Errorf("it says %q", got)
		}
		asked(t, e, "gd")
		wantAt(t, e, "a.sv:1:8")
		feed(t, e, "<space>Su_on")
		until(t, e, "found", func() bool { return !e.picker.loading })
		feed(t, e, "<ret>")
		wantAt(t, e, "b.sv:3:7")
	})
}

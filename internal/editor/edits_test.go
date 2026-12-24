package editor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
)

func uriOf(t *testing.T, file string) string {
	t.Helper()
	path, err := filepath.Abs(file)
	if err != nil {
		t.Fatal(err)
	}
	return lsp.URI(path)
}

func textEdit(line, from, to int, s string) string {
	return fmt.Sprintf(`{"range":%s,"newText":%q}`, rng(line, from, to), s)
}

func docText(e *Editor, t *testing.T, file string) string {
	t.Helper()
	path, _ := filepath.Abs(file)
	d, _ := e.docOrPath(path)
	if d == nil {
		return "not open"
	}
	return d.text.String()
}

func wantStatus(t *testing.T, e *Editor, want string) {
	t.Helper()
	if msg, _ := e.Status(); !strings.Contains(msg, want) {
		t.Errorf("it says %q, want %q", msg, want)
	}
}

func onDisk(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRename(t *testing.T) {
	project(t, "go.mod=", "a.go=one two\none\n", "b.go=x one\r\n", "c.go=c\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	a := e.view.doc
	s := a.servers[0]
	answer(s, "textDocument/prepareRename", `null`)
	asked(t, e, "<space>r")
	wantStatus(t, e, "this cannot have another name")
	answer(s, "textDocument/prepareRename", rng(0, 0, 3))
	answer(s, "textDocument/rename", fmt.Sprintf(`{"changes":{%q:[%s,%s],%q:[%s]}}`, uriOf(t, "a.go"), textEdit(1, 0, 3, "three"), textEdit(0, 0, 3, "three"), uriOf(t, "b.go"), textEdit(0, 2, 5, "three")))
	asked(t, e, "<space>r")
	if line, _ := e.Prompt().Line(); line != "one" {
		t.Errorf("the prompt has %q", line)
	}
	feed(t, e, "<ret>")
	wantStatus(t, e, "the name stays")
	answer(s, "textDocument/prepareRename", rng(0, 7, 4)) // ends before it starts
	asked(t, e, "<space>r")
	if line, _ := e.Prompt().Line(); line != "two" {
		t.Errorf("the prompt has %q", line)
	}
	feed(t, e, "<esc>")
	answer(s, "textDocument/prepareRename", rng(0, 0, 3))
	asked(t, e, "<space>r")
	asked(t, e, "<C-u>three<ret>")
	wantStatus(t, e, "one is now three: 3 changes in 2 files, which :wa writes")
	if e.view.doc != a || docText(e, t, "a.go") != "three two\nthree\n" || docText(e, t, "b.go") != "x three\r\n" || onDisk(t, "b.go") != "x one\r\n" {
		t.Errorf("there is %q and %q", docText(e, t, "a.go"), docText(e, t, "b.go"))
	}
	feed(t, e, "u")
	if docText(e, t, "a.go") != "one two\none\n" {
		t.Errorf("it is undone to %q", docText(e, t, "a.go"))
	}
	feed(t, e, "U:wa<ret>")
	if onDisk(t, "a.go")+onDisk(t, "b.go") != "three two\nthree\nx three\r\n" {
		t.Error("it is not written")
	}

	// All of it or nothing.
	before := docText(e, t, "a.go")
	for _, bad := range []struct{ edit, want string }{
		{fmt.Sprintf(`{"changes":{%q:[%s],%q:[%s]}}`, uriOf(t, "a.go"), textEdit(0, 0, 1, "X"), uriOf(t, "none.go"), textEdit(0, 0, 1, "X")), "there is no file none.go"},
		{fmt.Sprintf(`{"changes":{%q:[%s,%s]}}`, uriOf(t, "a.go"), textEdit(0, 0, 3, "X"), textEdit(0, 1, 2, "Y")), "overlaps"},
		{fmt.Sprintf(`{"documentChanges":[{"textDocument":{"uri":%q,"version":-3},"edits":[%s]}]}`, uriOf(t, "a.go"), textEdit(0, 0, 3, "X")), "changed meanwhile"},
		{`{"documentChanges":[{"kind":"delete","uri":"file:///none"}]}`, "there is no file"},
		{fmt.Sprintf(`{"documentChanges":[{"kind":"create","uri":%q}]}`, uriOf(t, "c.go")), "c.go exists already"},
		{`"error"`, "something is wrong"},
	} {
		answer(s, "textDocument/rename", bad.edit)
		asked(t, e, "<space>r")
		asked(t, e, "x<ret>")
		wantStatus(t, e, bad.want)
		if docText(e, t, "a.go") != before || docText(e, t, "c.go") != "not open" {
			t.Errorf("after %s there is %q", bad.want, docText(e, t, "a.go"))
		}
	}
}

func TestActions(t *testing.T) {
	project(t, "go.mod=", "a.go=one two\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	publish(t, e, s, "a.go", -1, `{"severity":1,"range":`+rng(0, 4, 7)+`,"message":"bad","data":[7]}`)
	edit := func(s string) string {
		return fmt.Sprintf(`{"changes":{%q:[%s]}}`, uriOf(t, "a.go"), textEdit(0, 0, 0, s))
	}
	answer(s, "textDocument/codeAction", fmt.Sprintf(`[{"title":"Z","kind":"source.x","command":{"title":"Z","command":"z"}},{"title":"R","kind":"refactor"},{"title":"no","disabled":{"reason":"x"}},{"title":"Q","kind":"quickfix","edit":%s}]`, edit("q")))
	answer(s, "codeAction/resolve", fmt.Sprintf(`{"title":"R","edit":{"documentChanges":[{"kind":"create","uri":%q},{"textDocument":{"uri":%[1]q},"edits":[%s]}]}}`, uriOf(t, "new.go"), textEdit(0, 0, 0, "new\n")))
	asked(t, e, "<space>a")
	rows, _ := e.Picker().Rows()
	if len(rows) != 3 || rows[0].Item != "Q" || rows[1].Item != "R" || rows[2].Item != "Z" {
		t.Fatalf("there are %+v", rows)
	}
	var said map[string]struct {
		Context struct {
			Diagnostics []struct{ Data []int }
		}
	}
	ask(t, s, "test/asked", nil, &said)
	if d := said["textDocument/codeAction"].Context.Diagnostics; len(d) != 1 || len(d[0].Data) != 1 {
		t.Errorf("it was told of %+v", d)
	}
	feed(t, e, "<ret>")
	wantDoc(t, e, "qone two\n")
	wantStatus(t, e, "Q: 1 change(s)")
	asked(t, e, "<space>a")
	asked(t, e, "R<ret>")
	if got := docText(e, t, "new.go"); got != "new\n" {
		t.Errorf("the new file has %q", got)
	}
	if _, err := os.Stat("new.go"); err == nil {
		t.Error("it is written already")
	}
	// A command changes things by itself, but only when told to.
	answer(s, "edit", edit("z"))
	asked(t, e, "<space>a")
	feed(t, e, "Z<ret>")
	until(t, e, "done", func() bool { return len(s.commands) == 0 })
	wantDoc(t, e, "zqone two\n")
	answered := false
	wantsEdit{s, []byte(edit("evil")), func(err error) { answered = err != nil }}.apply(e)
	wantDoc(t, e, "zqone two\n")
	if !answered {
		t.Error("the server may change what it wants")
	}
}

func TestFormat(t *testing.T) {
	project(t, "go.mod=", "a.go=  one\n  two\n  three\n", "b.sh=b\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	options := func(l LanguageOptions) { e.options.Languages = map[string]LanguageOptions{"go": l, "bash": l} }
	whole := func(s string) string {
		return fmt.Sprintf(`[{"range":{"start":{"line":0,"character":0},"end":{"line":99,"character":0}},"newText":%q}]`, s)
	}
	answer(s, "textDocument/formatting", whole("one\ntwo\nthree\n"))
	feed(t, e, "jjwdoa<esc>:w<ret>")
	if onDisk(t, "a.go") == "one\ntwo\nthree\n" {
		t.Error("it is formatted without being set to")
	}
	options(LanguageOptions{FormatOnSave: true})
	feed(t, e, "%di  one<ret><C-u>  two<ret><C-u>  three<ret><esc>ggjw")
	feed(t, e, ":w<ret>")
	wantStatus(t, e, "a.go written, 3 lines")
	if got := onDisk(t, "a.go"); got != "one\ntwo\nthree\n" {
		t.Errorf("written is %q", got)
	}
	wantAt(t, e, "a.go:2:1") // although the server replaces it all
	answer(s, "textDocument/formatting", `"error"`)
	feed(t, e, "ix<esc>:w<ret>")
	wantStatus(t, e, "a.go written, 3 lines, but not formatted: test: something is wrong")
	if got := onDisk(t, "a.go"); got != "one\nxtwo\nthree\n" {
		t.Errorf("written is %q", got)
	}
	feed(t, e, "ix<esc>:wa<ret>")
	wantStatus(t, e, "1 file(s) written, but not formatted")

	// Imports first, and then the rest.
	options(LanguageOptions{FormatOnSave: true, OrganiseImports: true})
	answer(s, "textDocument/codeAction", fmt.Sprintf(`[{"title":"O","kind":"source.organizeImports","edit":{"changes":{%q:[%s]}}}]`, uriOf(t, "a.go"), textEdit(0, 0, 0, "import\n")))
	answer(s, "textDocument/formatting", "["+textEdit(0, 0, 1, "I")+"]")
	feed(t, e, "ix<esc>:w<ret>")
	if got := onDisk(t, "a.go"); !strings.HasPrefix(got, "Import\none\n") {
		t.Errorf("written is %q", got)
	}

	// A program of one's own, also without a server.
	options(LanguageOptions{FormatOnSave: true, Formatter: []string{"sed", "s/b/formatted/"}})
	feed(t, e, ":open b.sh<ret>:w<ret>")
	if got := onDisk(t, "b.sh"); got != "formatted\n" {
		t.Errorf("written is %q", got)
	}
	for _, c := range [][]string{
		{"no formatter", "there is nothing to format this with"}, {"sh: oh no", "sh: oh no", "sh", "-c", "echo oh no >&2; exit 1"},
		{"nothing", "it gave nothing back", "true"}, {"missing", "not found", "heka-no-such-program"},
	} {
		options(LanguageOptions{Formatter: c[2:]})
		feed(t, e, ":format<ret>")
		wantStatus(t, e, c[1])
		wantDoc(t, e, "formatted\n")
	}
}

// The action that organises imports can have a command, with or without an edit, and what is to
// change then comes from the server while that runs.
func TestImportsByCommand(t *testing.T) {
	project(t, "go.mod=", "a.go=b\na\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	const command = `"title":"O","kind":"source.organizeImports","command":{"title":"O","command":"test/do"}`
	change := func(edits string) string { return fmt.Sprintf(`{"changes":{%q:[%s]}}`, uriOf(t, "a.go"), edits) }
	answer(s, "textDocument/codeAction", "[{"+command+"}]")
	answer(s, "edit", change(textEdit(0, 0, 1, "a")+","+textEdit(1, 0, 1, "b")))
	feed(t, e, ":organise-imports<ret>")
	wantDoc(t, e, "a\nb\n")

	answer(s, "textDocument/codeAction", "[{"+command+`,"edit":`+change(textEdit(0, 0, 0, "x"))+"}]")
	answer(s, "edit", change(textEdit(1, 0, 0, "y")))
	e.options.Languages = map[string]LanguageOptions{"go": {OrganiseImports: true}}
	feed(t, e, ":w<ret>")
	if got := onDisk(t, "a.go"); got != "xa\nyb\n" {
		t.Errorf("written is %q", got)
	}
	if len(s.commands) > 0 {
		t.Errorf("%d commands are still running", len(s.commands))
	}
}

func TestFormatSelection(t *testing.T) {
	project(t, "go.mod=", "a.go=  one\n  two\n  three\n  four\n")
	for _, ranges := range []bool{false, true} {
		conf := testServer()
		if ranges {
			conf = testServer("ranges")
		}
		e := withServers(t, conf)
		e.Resize(100, 30)
		feed(t, e, ":open a.go<ret>")
		until(t, e, "ready", allReady(e))
		s := e.view.doc.servers[0]
		if !ranges {
			// All of it is laid out, and only the lines that are selected change.
			answer(s, "textDocument/formatting", `[{"range":{"start":{"line":0,"character":0},"end":{"line":99,"character":0}},"newText":"one\ntwo\nthree\nfour\n"}]`)
			feed(t, e, "jw=")
			wantDoc(t, e, "  one\ntwo\n  three\n  four\n")
			feed(t, e, "jx=")
			wantDoc(t, e, "  one\ntwo\nthree\n  four\n")
			feed(t, e, "u")
			wantDoc(t, e, "  one\ntwo\n  three\n  four\n")
			feed(t, e, "gg=")
			feed(t, e, "gg=")
			wantStatus(t, e, "nothing to lay out")
			// With a program too.
			e.options.Languages = map[string]LanguageOptions{"go": {Formatter: []string{"sed", "s/^ *//"}}}
			feed(t, e, "ge=")
			wantDoc(t, e, "one\ntwo\n  three\nfour\n")
			continue
		}
		answer(s, "textDocument/rangeFormatting", "["+textEdit(1, 0, 2, "")+"]")
		feed(t, e, "jx=")
		wantDoc(t, e, "  one\ntwo\n  three\n  four\n")
		var said map[string]struct {
			Range   lsp.Range
			Options struct{ TabSize int }
		}
		ask(t, s, "test/asked", nil, &said)
		want := lsp.Range{Start: lsp.Position{Line: 1}, End: lsp.Position{Line: 1, Character: 5}}
		if got := said["textDocument/rangeFormatting"]; got.Range != want || got.Options.TabSize == 0 {
			t.Errorf("it was asked for %+v", got)
		}
		// Two selections are asked for one by one, and changed and undone together.
		answer(s, "textDocument/rangeFormatting", "["+textEdit(0, 0, 2, "")+"]")
		feed(t, e, "%s  one|  four<ret>=")
		wantDoc(t, e, "one\ntwo\n  three\n  four\n")
		var counts map[string]int
		ask(t, s, "test/counts", nil, &counts)
		if n := counts["textDocument/rangeFormatting"]; n != 3 {
			t.Errorf("it was asked %d times", n)
		}
		answer(s, "textDocument/rangeFormatting", `"error"`)
		feed(t, e, "=")
		wantStatus(t, e, "something is wrong")
	}
}

func TestFormatOnType(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n")
	e := withServers(t, testServer("ranges"))
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	count := func() int {
		var counts map[string]int
		ask(t, s, "test/counts", nil, &counts)
		return counts["textDocument/onTypeFormatting"]
	}
	answered := func() {
		t.Helper()
		until(t, e, "laid out", func() bool { return e.typeFormat.cancel == nil })
	}
	answer(s, "textDocument/onTypeFormatting", "["+textEdit(0, 0, 0, "    ")+"]")
	feed(t, e, "%di}")
	if count() != 0 {
		t.Error("it is asked without being set to")
	}
	e.options.Languages = map[string]LanguageOptions{"go": {FormatOnType: true}}
	feed(t, e, "<esc>%dia")
	if count() != 0 {
		t.Error("it is asked at any character")
	}
	feed(t, e, "}")
	answered()
	wantDoc(t, e, "    a}")
	feed(t, e, "b")
	wantDoc(t, e, "    a}b")
	// What was typed before the answer came stays, and so does the cursor.
	feed(t, e, "<esc>%dia}bc")
	answered()
	feed(t, e, "d")
	wantDoc(t, e, "    a}bcd")
	feed(t, e, "<esc>u")
	if got := e.view.doc.text.String(); strings.Contains(got, "a") && strings.HasPrefix(got, " ") {
		t.Errorf("it is undone to %q", got)
	}
	// So it is for a new line, where the cursor goes after what is put there.
	answer(s, "textDocument/onTypeFormatting", "["+textEdit(1, 0, 0, "  ")+"]")
	feed(t, e, "<esc>%dix<ret>")
	answered()
	feed(t, e, "y")
	wantDoc(t, e, "x\n  y")
	// What does not fit any more, or fails, is let go.
	answer(s, "textDocument/onTypeFormatting", `"error"`)
	feed(t, e, "}")
	answered()
	wantDoc(t, e, "x\n  y}")
	if msg, _ := e.Status(); msg != "" {
		t.Errorf("it says %q", msg)
	}
}

func TestDifferenceByLine(t *testing.T) {
	for _, c := range []struct {
		a, b string
		n    int
	}{
		{"", "", 0}, {"a", "", 1}, {"", "a\n", 1}, {"a\nb\nc\n", "a\nb\nc\n", 0}, {"a\nb\nc\n", "A\nb\nC\n", 2}, {"a\nb\nc\nd", "b\nc\nx\nd", 2},
		{"  a\n  b\n", "a\nb\n", 2}, {"é\n🙂\n", "è\n🙃\n", 2}, {"a\nb\n", "a\nb", 1}, {"x\na\ny\nb\nz", "a\nb\nc\nd", 3},
	} {
		changes := differenceByLine(c.a, c.b)
		set, err := edit.NewChangeSet(len(c.a), changes...)
		if err != nil || len(changes) != c.n {
			t.Errorf("from %q to %q are %v, %v, want %d", c.a, c.b, changes, err, c.n)
			continue
		}
		if got := set.Apply(text.New(c.a)).String(); got != c.b {
			t.Errorf("from %q to %q it is %q", c.a, c.b, got)
		}
	}
}

func TestRealEdits(t *testing.T) {
	open := func(t *testing.T, s lsp.Server, file string) *Editor {
		if _, err := exec.LookPath(s.Name); err != nil || testing.Short() {
			t.Skip("not installed, or the test is to be short")
		}
		s.Command = []string{s.Name}
		e := withServers(t, s)
		e.Resize(100, 30)
		feed(t, e, ":open "+file+"<ret>")
		until(t, e, "ready", allReady(e))
		return e
	}
	t.Run("gopls", func(t *testing.T) {
		project(t, "go.mod=module x\n\ngo 1.26\n", "a.go=package x\n\nfunc F() int {\n   return strings.Count(\"a\",\"a\")\n}\n", "b.go=package x\n\nvar b = F()\n")
		e := open(t, lsp.Server{Name: "gopls", Languages: []string{"go"}, Roots: []string{"go.mod"}}, "a.go")
		e.options.Languages = map[string]LanguageOptions{"go": {FormatOnSave: true, OrganiseImports: true}}
		asked(t, e, "gg/F<ret><space>r")
		asked(t, e, "ab<ret>")
		if got := docText(e, t, "b.go"); got != "package x\n\nvar b = Fab()\n" {
			t.Errorf("b.go has %q", got)
		}
		feed(t, e, ":w<ret>")
		if got, want := onDisk(t, "a.go"), "package x\n\nimport \"strings\"\n\nfunc Fab() int {\n\treturn strings.Count(\"a\", \"a\")\n}\n"; got != want {
			msg, _ := e.Status()
			t.Errorf("written is %q, want %q (%s)", got, want, msg)
		}
		// What can be done about an error that it found.
		feed(t, e, "gg/Count<ret>cRepeat<esc>")
		until(t, e, "found", func() bool { return len(e.view.doc.diagnostics) > 0 })
		feed(t, e, "ggo<ret>import \"os\"<esc>")
		until(t, e, "found", func() bool { return strings.Contains(foundIn(e.view.doc), "\"os\" imported and not used") })
		asked(t, e, "<space>a")
		if e.Picker() == nil {
			msg, _ := e.Status()
			t.Fatalf("there are no actions: %s", msg)
		}
		rows, _ := e.Picker().Rows()
		if len(rows) == 0 {
			t.Error("there are no actions")
		}
		feed(t, e, "Organize")
		asked(t, e, "<ret>")
		until(t, e, "mended", func() bool { return !strings.Contains(e.view.doc.text.String(), `"os"`) })
		feed(t, e, "geofunc H() { nope(1) }<esc>")
		until(t, e, "found", func() bool { return strings.Contains(foundIn(e.view.doc), "undefined: nope") })
		asked(t, e, "<space>a")
		if e.Picker() == nil {
			t.Fatal("there are no actions")
		}
		if rows, _ = e.Picker().Rows(); !strings.HasPrefix(rows[0].Detail, "quickfix") {
			t.Errorf("there are %+v", rows)
		}
		asked(t, e, "<ret>")
		until(t, e, "declared", func() bool { return strings.Contains(e.view.doc.text.String(), "func nope(") })
	})
	t.Run("sigils", func(t *testing.T) {
		project(t, ".sigils.yaml=filelists: [f.f]\n", "f.f=a.sv\nb.sv\n", "b.sv=module b(input logic a_i); endmodule\n", "a.sv=module a(input logic x_i);\n  b u_b(.a_i(x_i));\nendmodule\n")
		e := open(t, lsp.Server{Name: "sigils", Languages: []string{"systemverilog"}, Roots: []string{".sigils.yaml"}}, "a.sv")
		d := e.view.doc
		wantNames(t, e, d.servers[0], d.uri, "a")
		wantNames(t, e, d.servers[0], strings.Replace(d.uri, "a.sv", "b.sv", 1), "b", "a_i")
		asked(t, e, "gg/a_i<ret><space>r")
		asked(t, e, "<C-u>c_i<ret>")
		if a, b := docText(e, t, "a.sv"), docText(e, t, "b.sv"); !strings.Contains(a, ".c_i(x_i)") || !strings.Contains(b, "logic c_i") {
			msg, _ := e.Status()
			t.Errorf("there is %q and %q (%s)", a, b, msg)
		}
	})
}

// A file that is changed by something else, such as git, changes what there is to
// find in those that use it.
func TestRealWatch(t *testing.T) {
	if _, err := exec.LookPath("gopls"); err != nil || testing.Short() {
		t.Skip("not installed, or the test is to be short")
	}
	project(t, "go.mod=module x\n\ngo 1.26\n", "a.go=package x\n\nvar a = F()\n", "b.go=package x\n\nfunc F() int { return 1 }\n")
	e := withServers(t, lsp.Server{Name: "gopls", Command: []string{"gopls"}, Languages: []string{"go"}, Roots: []string{"go.mod"}})
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	d := e.view.doc
	seen := false // what it is doing, and then no more of it
	until(t, e, "loaded", func() bool {
		seen = seen || e.Progress() != ""
		return seen && e.Progress() == ""
	})
	time.Sleep(500 * time.Millisecond) // for it to say which files to watch, and those to be looked at
	if err := os.WriteFile("b.go", []byte("package x\n\nfunc G() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	until(t, e, "found", func() bool { return strings.Contains(foundIn(d), "undefined: F") })
}

// The user goes on with the text until there is a time for the question whether something
// may be deleted, and can have changed it by then.
func TestEditsAfterQuestion(t *testing.T) {
	for _, c := range []struct{ name, keys, want string }{
		{"text", "ixyz<esc>", "a.go: the text has changed meanwhile"},
		{"deleted", "i<esc>:open c.go<ret>ix<esc>", "c.go has changes that are not written"},
		{"closed", "i<esc>:bc<ret>", "a.go: the text has changed meanwhile"},
	} {
		t.Run(c.name, func(t *testing.T) {
			project(t, "go.mod=", "a.go=one\ntwo\n", "c.go=c\n")
			e := withServers(t, testServer())
			e.Resize(100, 30)
			feed(t, e, ":open a.go<ret>")
			until(t, e, "ready", allReady(e))
			s := e.view.doc.servers[0]
			s.commands = []*runningCommand{{}}
			e.prompt = &Prompt{} // which the question waits for
			serverDoes(s, "ask", "workspace/applyEdit", fmt.Sprintf(`{"edit":{"documentChanges":[{"textDocument":{"uri":%q},"edits":[%s]},{"kind":"delete","uri":%q}]}}`,
				uriOf(t, "a.go"), textEdit(1, 0, 3, "2"), uriOf(t, "c.go")))
			until(t, e, "asked", func() bool { return len(e.questions) > 0 })
			q := e.questions
			e.prompt, e.questions = nil, nil
			feed(t, e, c.keys)
			e.questions = q
			e.askNext()
			feed(t, e, "<down><ret>")
			wantStatus(t, e, c.want)
			if _, err := os.Stat("c.go"); err != nil {
				t.Error("it is deleted all the same")
			}
			if s := docText(e, t, "a.go"); strings.Contains(s, "2") {
				t.Errorf("a part of it is done: %q", s)
			}
		})
	}
}

func TestEditsOfHex(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n", "b.go=one two three four five\n", "c.go=\x00\x01one\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	feed(t, e, ":open b.go<ret>:xxd<ret>")
	dump := docText(e, t, "b.go")
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	answer(s, "textDocument/prepareRename", rng(0, 0, 3))
	for _, name := range []string{"b.go", "c.go"} {
		answer(s, "textDocument/rename", fmt.Sprintf(`{"changes":{%q:[%s],%q:[%s]}}`, uriOf(t, name), textEdit(0, 10, 14, "beef"), uriOf(t, "a.go"), textEdit(0, 0, 3, "beef")))
		asked(t, e, "<space>r")
		asked(t, e, "<C-u>beef<ret>")
		wantStatus(t, e, name+" is shown in hex")
	}
	if got := docText(e, t, "b.go"); got != dump {
		t.Errorf("the dump is now\n%s", got)
	}
	if got := docText(e, t, "a.go"); got != "one\n" {
		t.Errorf("a part of it is done: %q", got)
	}
}

func TestReversedEdit(t *testing.T) {
	e := newTest(t, "#[|]#one\ntwo\n")
	edits := []lsp.TextEdit{{Range: lsp.Range{Start: lsp.Position{Character: 3}}, Text: "x"}}
	if _, err := e.view.doc.changeOf(lsp.UTF16, nil, edits); err == nil {
		t.Error("a range that ends before it starts is taken")
	}
}

// Of edits that touch each other the one that begins first comes first, however they are listed.
func TestEditsInAnyOrder(t *testing.T) {
	line := func(from, to int, s string) lsp.TextEdit {
		return lsp.TextEdit{Range: lsp.Range{Start: lsp.Position{Line: from}, End: lsp.Position{Line: to}}, Text: s}
	}
	for _, c := range []struct {
		name  string
		edits []lsp.TextEdit
		want  string
	}{
		{"a line more and one after it", []lsp.TextEdit{line(1, 2, "b\nB\n"), line(2, 2, "c\n")}, "a\nb\nB\nc\nd\n"},
		{"the last first", []lsp.TextEdit{line(2, 2, "c\n"), line(1, 2, "b\nB\n")}, "a\nb\nB\nc\nd\n"},
		{"two at one place", []lsp.TextEdit{line(1, 1, "2\n"), line(1, 1, "1\n")}, "a\n2\n1\nb\nd\n"},
		{"before what is replaced", []lsp.TextEdit{line(1, 2, "B\nb\n"), line(1, 1, "1\n"), line(0, 1, "a\nA\n")}, "a\nA\n1\nB\nb\nd\n"},
	} {
		d := newDocument()
		d.text = text.New("a\nb\nd\n")
		change, err := d.changeOf(lsp.UTF16, nil, c.edits)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := change.Apply(d.text).String(); got != c.want {
			t.Errorf("%s: it is %q, want %q", c.name, got, c.want)
		}
	}
}

// A server has other characters for a \r in a line, and for what is not UTF-8. They are not put in
// the text for that.
func TestFormatOddText(t *testing.T) {
	for _, mode := range []string{"utf8", "utf16"} {
		project(t, "go.mod=", "a.go=x\n")
		if err := os.WriteFile("a.go", []byte("a\rb\n\xe9 = 'é'\ntwo\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		e := withServers(t, testServer(mode))
		e.Resize(100, 30)
		feed(t, e, ":open a.go<ret>")
		until(t, e, "ready", allReady(e))
		d := e.view.doc
		s := d.servers[0]
		feed(t, e, "ggjiq<esc>")
		if got, want := serverDoc(t, s, d.uri).Text, "a b\nq? = 'é'\ntwo\n"; got != want {
			t.Errorf("%s: the server has %q, want %q", mode, got, want)
		}
		answer(s, "textDocument/formatting", `[{"range":{"start":{"line":0,"character":0},"end":{"line":3,"character":0}},"newText":"a b\nq? = 'é'\n\ntwo\n"}]`)
		feed(t, e, ":format<ret>")
		if got, want := d.text.String(), "a\rb\nq\xe9 = 'é'\n\ntwo\n"; got != want {
			t.Errorf("%s: laid out it is %q, want %q", mode, got, want)
		}
	}
}

// The command of an action goes with its edit, and is not run without it.
func TestActionAfterQuestion(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n", "c.go=c\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	a, err := lsp.ParseAction([]byte(fmt.Sprintf(`{"title":"x","edit":{"documentChanges":[{"kind":"delete","uri":%q}]},"command":{"title":"x","command":"test/do"}}`, uriOf(t, "c.go"))))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		keys string
		runs int
	}{{"<ret>", 0}, {"<down><ret>", 1}} {
		e.doAction(s, a, e.versions())
		if e.settle(); e.Picker() == nil || len(s.commands) != 0 {
			t.Fatalf("it does not wait for the answer, with %d command(s) sent", len(s.commands))
		}
		if feed(t, e, c.keys); len(s.commands) != c.runs {
			t.Errorf("after %s there are %d command(s), want %d", c.keys, len(s.commands), c.runs)
		}
	}
}

// A file that has come to be since the edits were looked at is not written over.
func TestRenameToNewFile(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n", "c.go=c\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	s.commands = []*runningCommand{{}}
	e.prompt = &Prompt{} // which the question waits for
	serverDoes(s, "ask", "workspace/applyEdit", fmt.Sprintf(`{"edit":{"documentChanges":[{"kind":"rename","oldUri":%q,"newUri":%q},{"kind":"delete","uri":%q}]}}`,
		uriOf(t, "a.go"), uriOf(t, "b.go"), uriOf(t, "c.go")))
	until(t, e, "asked", func() bool { return len(e.questions) > 0 })
	writeTestFile(t, "b.go", "b\n", 0o644)
	e.prompt = nil
	e.askNext()
	feed(t, e, "<down><ret>")
	wantStatus(t, e, "b.go exists already")
	for name, want := range map[string]string{"a.go": "one\n", "b.go": "b\n", "c.go": "c\n"} {
		wantFile(t, name, want)
	}

	// Here it is the server that makes it, while :move waits for the answer.
	const filter = `"registerOptions":{"filters":[{"pattern":{"glob":"**/*.go"}}]}`
	serverDoes(s, "ask", "client/registerCapability", `{"registrations":[{"id":"1","method":"workspace/willRenameFiles",`+filter+`}]}`)
	wantAnswer(t, e, "null")
	answer(s, "workspace/willRenameFiles", fmt.Sprintf(`{"documentChanges":[{"kind":"rename","oldUri":%q,"newUri":%q}]}`, uriOf(t, "c.go"), uriOf(t, "d.go")))
	feed(t, e, ":open a.go<ret>:move d.go<ret>")
	wantStatus(t, e, "d.go exists")
	wantFile(t, "a.go", "one\n")
	wantFile(t, "d.go", "c\n")
}

// While a server is at a command the user types on. An edit of it that does not say which text it
// is for is for the one that the server knew then, or that it had made itself.
func TestCommandAfterTyping(t *testing.T) {
	for _, form := range []string{`{"changes":{%q:[%s]}}`, `{"documentChanges":[{"textDocument":{"uri":%q,"version":null},"edits":[%s]}]}`} {
		project(t, "go.mod=", "a.go=one\ntwo\nthree\n")
		e := withServers(t, testServer())
		e.Resize(100, 30)
		feed(t, e, ":open a.go<ret>")
		until(t, e, "ready", allReady(e))
		s := e.view.doc.servers[0]
		answer(s, "textDocument/codeAction", `[{"title":"Z","command":"test/do"}]`)
		answer(s, "edit", fmt.Sprintf(form, uriOf(t, "a.go"), textEdit(1, 0, 3, "2")))
		asked(t, e, "<space>a")
		feed(t, e, "Z<ret>ggOnew<esc>")
		until(t, e, "done", func() bool { return len(s.commands) == 0 })
		wantDoc(t, e, "new\none\n2\nthree\n")

		// Of two edits the second is for what the first has made.
		s.commands = []*runningCommand{{knows: e.versions()}}
		feed(t, e, "ggOnewer<esc>")
		for _, x := range []string{textEdit(0, 0, 0, "first\n"), textEdit(4, 0, 1, "second")} {
			version := e.view.doc.version
			serverDoes(s, "ask", "workspace/applyEdit", `{"edit":`+fmt.Sprintf(form, uriOf(t, "a.go"), x)+`}`)
			until(t, e, "changed", func() bool { return e.view.doc.version != version })
		}
		wantDoc(t, e, "first\nnewer\nnew\none\nsecond\nthree\n")
	}
}

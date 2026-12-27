package editor

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/snippet"
)

var allHelp = CompletionOptions{Auto: true, Length: 2, Documentation: true, SignatureHelp: true, Snippets: true, Paths: true, CommitCharacters: true}

// offered lists what there is to choose from, with the chosen one in brackets.
func offered(e *Editor) string {
	c := e.Completion()
	if c == nil {
		return ""
	}
	var out []string
	for i, it := range c.items {
		if i == c.chosen {
			out = append(out, "["+it.Label+"]")
		} else {
			out = append(out, it.Label)
		}
	}
	return strings.Join(out, " ")
}

// typing types, and waits for what the servers have to say about it, and the open buffers.
func typing(t *testing.T, e *Editor, keys string) {
	t.Helper()
	feed(t, e, keys)
	until(t, e, "completed", func() bool {
		return e.completion == nil || e.completion.waiting == 0 && !e.completion.searching
	})
}

func wantMenu(t *testing.T, e *Editor, want string) {
	t.Helper()
	if got := offered(e); got != want {
		t.Errorf("the menu is %q, want %q", got, want)
	}
}

func wantDoc(t *testing.T, e *Editor, want string) {
	t.Helper()
	if got := e.view.doc.text.String(); got != want {
		t.Errorf("the text is %q, want %q", got, want)
	}
}

func TestComplete(t *testing.T) {
	project(t, "go.mod=", "a.go=top\n\n")
	e := withServers(t, testServer())
	e.options.Completion = allHelp
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	reset := func() { feed(t, e, "<esc>%ditop<ret>") }
	answer(s, "textDocument/completion", `[{"label":"forty","sortText":"2"},{"label":"Format","sortText":"1","kind":3,"insertText":"Format($1)$0","insertTextFormat":2},{"label":"afford"},{"label":"fox","sortText":"0"},{"label":"zip"}]`)
	answer(s, "completionItem/resolve", `{"label":"x","documentation":"all about it"}`)

	reset()
	typing(t, e, "f")
	wantMenu(t, e, "") // it is too little
	typing(t, e, "o")
	wantMenu(t, e, "fox forty Format afford")
	typing(t, e, "r")
	wantMenu(t, e, "forty Format afford") // without asking again, so that it comes at once
	typing(t, e, "<backspace>")
	wantMenu(t, e, "fox forty Format afford")
	typing(t, e, "<C-p>")
	wantMenu(t, e, "fox forty Format [afford]")
	typing(t, e, "<tab><tab><tab>")
	wantMenu(t, e, "fox [forty] Format afford")
	until(t, e, "resolved", func() bool { return e.Completion().About() != nil })
	typing(t, e, "<ret>")
	wantMenu(t, e, "")
	wantDoc(t, e, "top\nforty")
	// With nothing chosen, enter is a new line.
	reset()
	typing(t, e, "fo<ret>")
	wantDoc(t, e, "top\nfo\n")
	wantMenu(t, e, "")

	// What it needs to be repeated is what was chosen, and not how.
	reset()
	typing(t, e, "fo")
	typing(t, e, "<tab><ret>x")
	feed(t, e, "<esc>")
	answer(s, "textDocument/completion", `[]`)
	feed(t, e, "o<esc>.")
	wantDoc(t, e, "top\nfoxx\n\n")
	reset()
	answer(s, "textDocument/completion", `[{"label":"fox"}]`)
	feed(t, e, "<esc>QA")
	typing(t, e, "fo")
	typing(t, e, "<C-y> ")
	feed(t, e, "<esc>Qq")
	wantDoc(t, e, "top\nfox fox ")

	// All cursors get it.
	feed(t, e, "<esc>%difo a<ret>xx fo<ret>fo")
	feed(t, e, "<esc>ggC")
	feed(t, e, ",%sfo<ret>a")
	typing(t, e, "<C-x>")
	typing(t, e, "<C-y>")
	wantDoc(t, e, "fox a\nxx fox\nfox")

	// Ranges of the server, text that is typed in the meantime, and an edit
	// elsewhere.
	feed(t, e, "<esc>%ditop<ret>")
	answer(s, "textDocument/completion", fmt.Sprintf(`{"isIncomplete":true,"items":[{"label":"a.b","filterText":"x.foo","textEdit":{"range":%s,"newText":"B"},"additionalTextEdits":[{"range":%s,"newText":"new\n"}]}]}`, rng(1, 0, 4), rng(0, 0, 0)))
	typing(t, e, "x")
	typing(t, e, ".f")
	feed(t, e, "oo") // not waiting
	typing(t, e, "")
	wantMenu(t, e, "a.b")
	typing(t, e, "<C-y>")
	wantDoc(t, e, "new\ntop\nB")
	feed(t, e, "<esc>u")
	wantDoc(t, e, "")

	// When it is closed or not there.
	answer(s, "textDocument/completion", `[{"label":"fox"}]`)
	for _, keys := range []string{"fo<esc>", "fo<left>", "fo ", "fo<C-e>", "fo<backspace><backspace>", "fo<C-w>", "12", "'fo", "// fo", "fo<C-r>/", "foz"} {
		reset()
		start := strings.TrimRight(keys, "fo")
		feed(t, e, start)
		until(t, e, "parsed", func() bool { return !e.view.doc.syntax.parsing })
		typing(t, e, keys[len(start):])
		if offered(e) != "" {
			t.Errorf("after %s there is %s", keys, offered(e))
		}
	}
	e.options.Completion.Auto = false
	reset()
	typing(t, e, "fo")
	wantMenu(t, e, "")
	typing(t, e, "<C-x>")
	wantMenu(t, e, "fox")
	typing(t, e, "<C-e>zz<C-x>")
	if msg, _ := e.Status(); offered(e) != "" || msg != "there is nothing that this could become" {
		t.Errorf("there is %q, and it says %q", offered(e), msg)
	}
}

// An accent goes with the letter before it, and what an emoji ends with goes with the emoji.
func TestWordBefore(t *testing.T) {
	for in, want := range map[string]string{"a fo": "fo", "a be\u0301": "be\u0301", "a ❤️": "", "a ❤️fo": "fo", "a.": ""} {
		if got := in[wordBefore(in):]; got != want {
			t.Errorf("the word before the end of %q is %q, want %q", in, got, want)
		}
	}
}

func TestSnippets(t *testing.T) {
	e := newTest(t, "\t#[x|]#\n")
	e.Resize(100, 30)
	e.options.Completion = allHelp
	e.options.Snippets = []snippet.Entry{
		{Prefix: "dff", Body: "always @(${1:clk})\n\t${2:q} <= $2 + ${3:d};\n$0"},
		{Prefix: "nest", Body: "f(${1:int ${2:x}})"}, {Prefix: "inner", Body: "f(${2:int ${1:x}})"}, {Prefix: "touch", Body: "f(${1:a}${2:b})"},
		{Prefix: "twice", Body: "$1$1"}, {Prefix: "around", Body: "<${1:x}$2$1>"}, {Prefix: "four", Body: "$1$1$1-$1"},
		{Prefix: "par-en", Body: "(${1:a})"}, {Prefix: "file", Body: "$TM_FILENAME|$TM_LINE_NUMBER|$NOPE"}, {Prefix: "dfx", Body: "no", Language: "tcl"},
	}
	for _, c := range []struct{ keys, want string }{
		{"dff<C-y>", "\talways @(clk)\n\t\tq <= q + d;\n\t"},
		{"dff<C-y>ck<tab>r<tab>e<tab>!", "\talways @(ck)\n\t\tr <= r + e;\n\t!"}, // both of 2 at once
		{"dff<C-y><tab>r<S-tab>ck<tab><tab><tab>!", "\talways @(ck)\n\t\tr <= r + d;\n\t!"},
		{"dff<C-y><backspace>x", "\talways @(x)\n\t\tq <= q + d;\n\t"},
		{"dff<C-y><right>x", "\talways @(clk)x\n\t\tq <= q + d;\n\t"},
		{"dff<C-y><right><tab>", "\talways @(clk)\t\n\t\tq <= q + d;\n\t"},
		{"dff<C-y><tab>z<esc>ix", "\talways @(clk)\n\t\tzx <= z + d;\n\t"}, // one cursor is left
		{"par-en<C-y>b<tab>c", "\t(b)c"},
		{"pa<C-y>par<C-y>b<tab><tab>c", "\t((b))c"}, // one in another
		{"nest<C-y><tab>y<S-tab>z", "\tf(z)"},       // what is typed at the inner one is in the outer one too
		{"inner<C-y>yy<tab>z", "\tf(z)"},
		{"inner<C-y>yy", "\tf(int yy)"},
		{"touch<C-y><tab>yy<S-tab>z", "\tf(zyy)"},
		{"twice<C-y>ab<tab>c", "\tababc"},
		{"twice<C-y>ab<left>c", "\tacbacb"},
		{"twice<C-y>ab<backspace><backspace>cd<tab>!", "\tcdcd!"},
		{"twice<C-y>pa<C-y>b<tab>c<tab>!", "\t(b)c(b)c!"}, // one in another
		{"twice<C-y>ab<esc>i!", "\tab!ab"},                // one cursor is left
		{"around<C-y>ab<tab>y<tab>!", "\t<abyab>!"},
		{"around<C-y>ab<tab>y<S-tab>z", "\t<zyz>"},
		{"four<C-y>ab<tab>!", "\tababab-ab!"},
		{"file<C-y>", "\t|1|NOPE"},
		{"df<C-n>", "\tdf"},
	} {
		feed(t, e, "<esc>%di<tab>")
		feed(t, e, c.keys)
		if got := strings.TrimSuffix(e.view.doc.text.String(), "\n"); got != c.want {
			t.Errorf("%s gives %q, want %q", c.keys, got, c.want)
		}
	}
	wantMenu(t, e, "[dff]")
	if a := e.Completion().About(); a == nil || a.H != 5 {
		t.Errorf("about a snippet there is %+v", a)
	}
	// It can be repeated, stops and all.
	feed(t, e, "<esc>%di<ret><esc>")
	feed(t, e, "ggipa<C-y>b<tab>c<esc>j.")
	wantDoc(t, e, "(b)c\n(b)c")
	if e.fill != nil {
		t.Error("the snippet is still being filled in")
	}
	// More cursors.
	feed(t, e, "<esc>%dipa<ret>pa<esc>%<A-s>a<C-x><C-y>z<tab>!")
	wantDoc(t, e, "(z)!\n(z)!")
	feed(t, e, "<esc>%ditwice<ret>twice<esc>%<A-s>a<C-x><C-y>zy<tab>!")
	wantDoc(t, e, "zyzy!\nzyzy!")
	feed(t, e, "<esc>u")
	wantDoc(t, e, "twice\ntwice")
}

func TestSignature(t *testing.T) {
	project(t, "go.mod=", "a.go=top\n\n")
	e := withServers(t, testServer())
	e.options.Completion = allHelp
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	active := func() string {
		h := e.Signature()
		if h == nil {
			return ""
		}
		for _, sp := range h.lines[0].Spans {
			if sp.Scope == ActiveScope {
				return sp.Text
			}
		}
		return "none"
	}
	sig := func(n int) {
		answer(s, "textDocument/signatureHelp", fmt.Sprintf(`{"signatures":[{"label":"f(a int, int b)","parameters":[{"label":"a int"},{"label":[9,14]}]}],"activeParameter":%d}`, n))
	}
	sig(0)
	feed(t, e, "gei")
	feed(t, e, "f")
	if e.signature.cancel != nil {
		t.Error("it asks without a call")
	}
	feed(t, e, "(")
	until(t, e, "shown", func() bool { return active() == "a int" })
	sig(1)
	feed(t, e, "x,")
	until(t, e, "at the next", func() bool { return active() == "int b" })
	sig(2)
	feed(t, e, "x")
	until(t, e, "at none", func() bool { return active() == "none" })
	answer(s, "textDocument/signatureHelp", `null`)
	feed(t, e, ")")
	until(t, e, "closed", func() bool { return e.Signature() == nil })
	sig(0)
	feed(t, e, "(")
	until(t, e, "shown", func() bool { return active() == "a int" })
	feed(t, e, "<esc>")
	if e.Signature() != nil {
		t.Error("it is there in normal mode")
	}
}

func TestRealCompletion(t *testing.T) {
	for _, c := range []struct{ server, lang, root, files, keys, pick, want string }{
		{"gopls", "go", "go.mod", "go.mod=module x\n\ngo 1.26\n|a.go=package x\n\nfunc F() {\n\t\n}\n", "ge3ggostrings.Bui", "Builder", "package x\n\nimport \"strings\"\n\nfunc F() {\n\tstrings.Builder"},
		{"gopls", "go", "go.mod", "go.mod=module x\n\ngo 1.26\n|a.go=package x\n\nimport \"fmt\"\n\nfunc F() {\n}\n", "5ggofmt.Prin", "Print", "package x\n\nimport \"fmt\"\n\nfunc F() {\n\tfmt.Print()"},
		{"sigils", "systemverilog", ".sigils.yaml", ".sigils.yaml=filelists: [f.f]\n|f.f=a.sv\n|a.sv=module one(input logic a_i, output logic b_o); endmodule\nmodule two;\n  one u_one(\n  );\nendmodule\n", "3ggA.b", "b_o", "module one(input logic a_i, output logic b_o); endmodule\nmodule two;\n  one u_one(.b_o()"},
	} {
		t.Run(c.server+" "+c.pick, func(t *testing.T) {
			if _, err := exec.LookPath(c.server); err != nil || testing.Short() {
				t.Skip("not installed, or the test is to be short")
			}
			files := strings.Split(c.files, "|")
			project(t, files...)
			name, _, _ := strings.Cut(files[len(files)-1], "=")
			e := withServers(t, lsp.Server{Name: c.server, Command: []string{c.server}, Languages: []string{c.lang}, Roots: []string{c.root}})
			e.options.Completion, e.options.AutoPairs = allHelp, true
			e.Resize(100, 30)
			feed(t, e, ":open "+name+"<ret>")
			until(t, e, "ready", allReady(e))
			feed(t, e, c.keys)
			has := func() bool { return strings.HasPrefix(strings.Trim(offered(e), "[]"), c.pick) }
			until(t, e, "completed", func() bool {
				if e.completion == nil || e.completion.waiting == 0 && !has() {
					feed(t, e, "<C-x>") // it may still have been loading
				}
				return has()
			})
			feed(t, e, "<C-y>")
			if got := e.view.doc.text.String(); !strings.HasPrefix(got, c.want) {
				t.Errorf("the text is\n%s\nwant it to begin with\n%s", got, c.want)
			}
			wantSyncedText(t, e)
		})
	}
}

// wantSyncedText checks that what a real server was told of is what there is.
func wantSyncedText(t *testing.T, e *Editor) {
	t.Helper()
	if msg, isErr := e.Status(); isErr {
		t.Errorf("it says %q", msg)
	}
	if log := e.servers.log.String(); strings.Contains(log, "failed") {
		t.Errorf("the log has\n%s", log)
	}
}

func TestCompletionRest(t *testing.T) {
	project(t, "go.mod=", "a.go=top\n\n")
	e := withServers(t, testServer())
	e.options.Completion = allHelp
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	answer(s, "completionItem/resolve", `{"label":"x"}`)
	// fresh has "foobar" in the second line, with the cursor after foo.
	fresh := func(items string) {
		t.Helper()
		answer(s, "textDocument/completion", items)
		feed(t, e, "<esc>%ditop<ret>bar<left><left><left>f")
		typing(t, e, "oo")
	}

	// What comes after the cursor stays or goes, as one likes.
	two := fmt.Sprintf(`[{"label":"fooX","textEdit":{"newText":"fooX","insert":%s,"replace":%s}}]`, rng(1, 0, 2), rng(1, 0, 5)) // it was asked at fo
	for _, c := range []struct {
		items, key, want string
		replace          bool
	}{
		{two, "<C-y>", "fooXbar", false}, {two, "<A-ret>", "fooX", false}, {two, "<C-y>", "fooX", true}, {two, "<A-ret>", "fooXbar", true},
		{`[{"label":"fooX"}]`, "<C-y>", "fooXbar", false}, {`[{"label":"fooX"}]`, "<A-ret>", "fooX", false},
		// The server has only one way for this.
		{fmt.Sprintf(`[{"label":"fooX","textEdit":{"newText":"fooX","range":%s}}]`, rng(1, 0, 2)), "<A-ret>", "fooXbar", false},
	} {
		e.options.Completion.Replace = c.replace
		fresh(c.items)
		typing(t, e, c.key)
		wantDoc(t, e, "top\n"+c.want)
	}
	e.options.Completion.Replace = false

	// Characters that can only come after it, its own or those of the server.
	for _, c := range []struct{ items, keys, want string }{
		{`[{"label":"fooX","commitCharacters":["."]}]`, "<tab>.", "fooX.bar"},
		{`[{"label":"fooX","commitCharacters":["."]}]`, ".", "foo.bar"}, // none is chosen
		{`[{"label":"fooX","commitCharacters":["."]}]`, "<tab>;", "foo;bar"},
		{`[{"label":"fooX"}]`, "<tab>;", "fooX;bar"},
		{`[{"label":"fooX","insertText":"fooX($1)","insertTextFormat":2,"commitCharacters":["("]}]`, "<tab>(", "fooX()bar"},
	} {
		fresh(c.items)
		typing(t, e, c.keys)
		wantDoc(t, e, "top\n"+c.want)
	}
	e.options.Completion.CommitCharacters = false
	fresh(`[{"label":"fooX"}]`)
	typing(t, e, "<tab>;")
	wantDoc(t, e, "top\nfoo;bar")
	e.options.Completion.CommitCharacters = true

	// Some is only known once the server is asked, which has to be before the text is another one.
	plain := `[{"label":"fooX"}]`
	late := fmt.Sprintf(`{"label":"fooX","additionalTextEdits":[{"range":%s,"newText":"import\n"}],"command":{"title":"x","command":"test/do"}}`, rng(0, 0, 0))
	imported := func() bool { return strings.HasPrefix(e.view.doc.text.String(), "import") }
	answer(s, "completionItem/resolve", late)
	fresh(plain)
	feed(t, e, "<C-y>")
	wantDoc(t, e, "import\ntop\nfooXbar")
	feed(t, e, "yz")
	wantDoc(t, e, "import\ntop\nfooXyzbar")
	var said map[string]struct{ Command string }
	ask(t, s, "test/asked", nil, &said)
	if c := said["workspace/executeCommand"].Command; c != "test/do" {
		t.Errorf("the server was told to do %q", c)
	}
	feed(t, e, "<esc>u")
	wantDoc(t, e, "")

	// The server is asked about the item as it is in the newest list, which can be on its way.
	list := func(n int) string {
		return fmt.Sprintf(`{"isIncomplete":true,"items":[{"label":"fooXY","data":%d}]}`, n)
	}
	fresh(list(1))
	answer(s, "textDocument/completion", list(2))
	var before, after map[string]int
	ask(t, s, "test/counts", nil, &before)
	feed(t, e, "X<C-y>")
	wantDoc(t, e, "import\ntop\nfooXYbar")
	var about map[string]struct{ Data int }
	ask(t, s, "test/asked", nil, &about)
	ask(t, s, "test/counts", nil, &after)
	const resolve = "completionItem/resolve"
	if n := after[resolve] - before[resolve]; n != 1 || about[resolve].Data != 2 {
		t.Errorf("it was asked %d times, the last time about the item of list %d", n, about[resolve].Data)
	}

	// A menu for the next word stays where that begins.
	fresh(plain)
	feed(t, e, "<C-y>")
	answer(s, "textDocument/completion", `[{"label":"barbar"}]`)
	feed(t, e, " ba")
	until(t, e, "imported", imported)
	until(t, e, "completed", func() bool { return e.completion != nil && e.completion.waiting == 0 })
	if c, d := e.completion, e.view.doc; d.text.Text(c.start, e.cursor(e.view)) != "ba" {
		t.Errorf("the menu is about what is from %d on in %q", c.start, d.text)
	}
	feed(t, e, "<esc>u")

	// It is known already if one has looked at it.
	fresh(plain)
	feed(t, e, "<tab>")
	until(t, e, "known", func() bool { return e.completion.items[0].full })
	feed(t, e, "<C-y>")
	wantDoc(t, e, "import\ntop\nfooXbar")

	// If it takes too long it comes later, and is still the same step to undo.
	busy := func() {
		for range 5 {
			s.client.Notify("test/slow", nil) // a tenth of a second
		}
	}
	fresh(plain)
	busy()
	feed(t, e, "<C-y>y")
	wantDoc(t, e, "top\nfooXybar")
	until(t, e, "imported", imported)
	feed(t, e, "z")
	wantDoc(t, e, "import\ntop\nfooXyzbar")
	feed(t, e, "<esc>u")
	wantDoc(t, e, "")

	// Once it is undone it is too late, also if there is something else by then.
	fresh(plain)
	busy()
	feed(t, e, "<C-y><esc>uiother<esc>")
	for enough := time.After(500 * time.Millisecond); enough != nil; {
		select {
		case m := <-e.Messages():
			e.Handle(m)
		case <-enough:
			enough = nil
		}
	}
	if imported() {
		t.Error("it is added to what was undone")
	}
}

// Where a completion is repeated there can be something else before the cursor, or after it, and
// that stays.
func TestRepeatCompletion(t *testing.T) {
	project(t, "go.mod=", "a.go=x\n")
	e := withServers(t, testServer())
	e.options.Completion = allHelp
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	const word = `[{"label":"foobar"}]`
	over := fmt.Sprintf(`[{"label":"foobar","textEdit":{"newText":"foobar","insert":%s,"replace":%s}}]`, rng(0, 0, 3), rng(0, 0, 5))
	for _, c := range []struct{ name, text, item, key, again, want string }{
		{"the same", "fo\nfo\n", word, "<C-y>", "jgl.", "foobar\nfoobar\n"},
		{"another character", "fo\n漢\n", word, "<C-y>", "jgl.", "foobar\n漢foobar\n"},
		{"another word", "fo\nab\n", word, "<C-y>", "jgl.", "foobar\nabfoobar\n"},
		{"no word", "fo\nx = (\n", word, "<C-y>", "jgl.", "foobar\nx = (foobar\n"},
		{"several cursors", "fo\nfo\nab\nx(", word, "<C-y>", "jCCgl.", "foobar\nfoobar\nabfoobar\nx(foobar"},
		{"in a macro", "fo\nab\n", word, "<C-y>", "jglq", "foobar\nabfoobar\n"},
		{"what comes after it", "foxy\nfoxy\nfoab\n", over, "<A-ret>", "jghl.jghl.", "foobar\nfoobar\nfoobarab\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			feed(t, e, "<esc>,%di")
			e.HandlePaste(c.text)
			answer(s, "textDocument/completion", c.item)
			feed(t, e, "<esc>ggghlQa")
			typing(t, e, "o")
			wantMenu(t, e, "foobar")
			feed(t, e, c.key+"<esc>Q"+c.again)
			wantDoc(t, e, c.want)
		})
	}
}

// A server can change the text while the menu is there, and what is chosen then still takes the
// place of what was typed for it.
func TestMenuFollowsChanges(t *testing.T) {
	for _, c := range []struct{ name, text, at, edit, typed, want string }{
		{"moved in after a new line", "", "", textEdit(1, 0, 0, "    "), "x<ret>fo", "x\n    foobar"},
		{"moved out after a brace", "", "", textEdit(0, 0, 4, ""), "    }fo", "}foobar"},
		{"moved in after a brace", "", "", textEdit(0, 0, 0, "    "), "a }fo", "    a }foobar"},
		{"with text after it", "x\n  (important)\n", "ggjll", textEdit(1, 0, 2, ""), "}fo", "x\n}foobar(important)\n"},
		{"a line above", "x\n(y)\n", "ggjl", textEdit(0, 0, 0, "new\n"), "}fo", "new\nx\n(}foobary)\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			project(t, "go.mod=", "a.go="+c.text)
			e := withServers(t, testServer("ranges"))
			e.options.Completion = allHelp
			e.options.Snippets = []snippet.Entry{{Prefix: "foo", Body: "foobar"}}
			e.options.Languages = map[string]LanguageOptions{"go": {FormatOnType: true}}
			e.Resize(100, 30)
			feed(t, e, ":open a.go<ret>")
			until(t, e, "ready", allReady(e))
			answer(e.view.doc.servers[0], "textDocument/onTypeFormatting", "["+c.edit+"]")
			feed(t, e, c.at+"i"+c.typed)
			wantMenu(t, e, "foo")
			until(t, e, "laid out", func() bool { return e.typeFormat.cancel == nil })
			wantMenu(t, e, "foo")
			feed(t, e, "<C-y>")
			wantDoc(t, e, c.want)
		})
	}
}

// Some take the place of an expression before the word, which can go over several lines. For that
// they have an edit that deletes it.
// What there is to say about an item is read once, and not at each key.
func TestCompletionReadOnce(t *testing.T) {
	e := newTest(t, "#[x|]#\n")
	e.Resize(100, 30)
	e.options.Completion = allHelp
	e.options.Snippets = []snippet.Entry{{Prefix: "select", Body: "select 1"}, {Prefix: "selected", Body: "select 2"}}
	feed(t, e, "ise<C-n>")
	first := e.completion.about
	feed(t, e, "<C-n>")
	second := e.completion.about
	if first == nil || second == nil || first == second {
		t.Fatal("there is nothing about the two")
	}
	for _, c := range []struct {
		key  string
		want *Hover
	}{{"<C-p>", first}, {"l", first}, {"e", first}, {"<C-n>", second}, {"c", second}, {"<C-p>", first}} {
		if feed(t, e, c.key); e.completion.about != c.want {
			t.Errorf("after %s it is read again, or is about the other one", c.key)
		}
	}
}

func TestCompletePostfix(t *testing.T) {
	project(t, "go.mod=", "a.go=x\n")
	e := withServers(t, testServer())
	e.options.Completion = allHelp
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	for _, c := range []struct{ text, item, want string }{
		{"let x = foo.bar().",
			fmt.Sprintf(`{"label":"dbg","textEdit":{"range":%s,"newText":"dbg!(foo.bar())"},"additionalTextEdits":[%s]}`, rng(0, 18, 20), textEdit(0, 8, 18, "")),
			"let x = dbg!(foo.bar())"},
		{"let x = foo\n    .bar().",
			fmt.Sprintf(`{"label":"dbg","textEdit":{"range":%s,"newText":"dbg!(foo\n    .bar())"},"additionalTextEdits":[{"range":{"start":{"line":0,"character":8},"end":{"line":1,"character":11}},"newText":""}],"insertTextMode":1}`, rng(1, 11, 13)),
			"let x = dbg!(foo\n    .bar())"},
	} {
		answer(s, "textDocument/completion", "["+c.item+"]")
		feed(t, e, "<esc>%di")
		e.HandlePaste(c.text)
		typing(t, e, "db")
		wantMenu(t, e, "dbg")
		feed(t, e, "<C-y>")
		wantDoc(t, e, c.want)
	}
}

// A server that has more than it gave, and then fails, is asked once for each key.
func TestCompletionFails(t *testing.T) {
	project(t, "go.mod=", "a.go=top\n")
	e := withServers(t, testServer())
	e.options.Completion = allHelp
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	const completion = "textDocument/completion"
	answer(s, completion, `{"isIncomplete":true,"items":[{"label":"foobar"}]}`)
	typing(t, e, "ofo")
	answer(s, completion, `"no list"`)
	var before, after map[string]int
	ask(t, s, "test/counts", nil, &before)
	typing(t, e, "o")
	typing(t, e, "b")
	wantMenu(t, e, "foobar")
	ask(t, s, "test/counts", nil, &after)
	if n := after[completion] - before[completion]; n != 2 {
		t.Errorf("it is asked %d times for two keys", n)
	}
	answer(s, completion, `{"isIncomplete":true,"items":[{"label":"foobaz"}]}`)
	typing(t, e, "a")
	wantMenu(t, e, "foobaz")
}

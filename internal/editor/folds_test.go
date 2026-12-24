package editor

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

var allFolds = FoldingOptions{Markers: true, Marker: [2]string{"{{{", "}}}"}, StartClosed: CloseMarkers}

// rowsOf returns the first words of the lines in sight, with how many each stands for.
func rowsOf(e *Editor) string {
	v := e.view
	var out []string
	for row := range v.height {
		line := v.LineAt(row)
		if line > lastLine(v.doc.text) {
			break
		}
		s := strings.TrimSpace(lineText(v.doc, line))
		if n := v.Hidden(line); n > 0 {
			s += fmt.Sprintf("+%d", n)
		}
		out = append(out, s)
	}
	return strings.Join(out, "|")
}

func wantRows(t *testing.T, e *Editor, want string) {
	t.Helper()
	if got := rowsOf(e); got != want {
		t.Errorf("it shows %q, want %q", got, want)
	}
}

// The mapping of rows has to agree with one that is slow and plain to see.
func TestFoldRows(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 500 {
		n := 1 + r.IntN(30)
		d := newDocument()
		d.text = text.New(strings.Repeat("x\n", n))
		lines := d.text.Lines()
		hidden := make([]bool, lines)
		for range r.IntN(6) {
			a := r.IntN(lines)
			b := a + r.IntN(lines-a)
			d.folded.closed = append(d.folded.closed, span{d.text.LineStart(a), d.text.LineEnd(b)})
			for i := a + 1; i <= b; i++ {
				hidden[i] = true
			}
		}
		var shown []int
		for i, h := range hidden {
			if !h {
				shown = append(shown, i)
			}
		}
		v := &View{doc: d, top: shown[r.IntN(len(shown))]}
		head, index := 0, -1
		for line := range lines {
			if !hidden[line] {
				head = line
				index++
			}
			if got := v.head(line); got != head {
				t.Fatalf("line %d shows on %d, want %d", line, got, head)
			}
			if got := v.count(line); got != index {
				t.Fatalf("before line %d there are %d, want %d", line, got, index)
			}
			end := head
			for end+1 < lines && hidden[end+1] {
				end++
			}
			if got := v.foldEnd(line); got != end {
				t.Fatalf("line %d goes on to %d, want %d", line, got, end)
			}
			by := r.IntN(2*lines) - lines
			if got, want := v.step(line, by), shown[max(min(index+by, len(shown)-1), 0)]; got != want {
				t.Fatalf("%d from line %d is %d, want %d", by, line, got, want)
			}
		}
		for row := range shown {
			if got := v.nth(row); got != shown[row] {
				t.Fatalf("number %d is %d, want %d", row, got, shown[row])
			}
		}
		if v.nth(len(shown)) < lines {
			t.Fatal("there is a line past the end")
		}
	}
}

func TestMarkerFolds(t *testing.T) {
	for _, c := range []struct{ file, in, want string }{
		{"a.go", "// {{{ a\nx\n// }}}\n", "[{0 2}]"},
		{"a.go", "x := y{{{1}}}\nz{{{\n}}}\n", "[]"}, // code
		{"a.go", "x // {{{\n/* {{{ */\n/* }}} */\n// }}}\n", "[{1 2} {0 3}]"},
		{"a.go", "// {{{ }}}\n", "[]"},
		{"a.go", "// {{{\nx\n", "[]"}, // no end
		{"a.go", "// }}}\nx\n", "[]"},
		{"a.go", "// {{{1\na\n// {{{2\nb\n// {{{1\nc\n", "[{2 3} {0 3} {4 5}]"},
		{"a.go", "// {{{1\na\n// {{{2\nb\n// }}}1\nc\n", "[{2 4} {0 4}]"},
		{"a.txt", "{{{\nx\n}}}", "[{0 2}]"},
		{"a.tcl", "# {{{\r\nx\r\n# }}}\r\n", "[{0 2}]"},
	} {
		project(t, c.file+"="+c.in)
		d, err := openDocument(c.file)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(d.markerFolds(allFolds.Marker)); got != c.want {
			t.Errorf("%q has %s, want %s", c.in, got, c.want)
		}
	}
}

// Folds of the grammar that have one end of a pair of markers in them are left out, and with many of
// both they are not compared one by one.
func TestFoldsAcrossMarkers(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	some := func(n int) (out []fold) {
		for range r.IntN(n) {
			a := r.IntN(2 * n)
			out = append(out, fold{a, a + r.IntN(n)})
		}
		return out
	}
	across := func(a, b fold) bool { return a.first < b.first && b.first <= a.last && a.last < b.last }
	for range 20_000 {
		folds, marked := some(12), some(12)
		var want []fold
		for _, f := range folds {
			if !slices.ContainsFunc(marked, func(m fold) bool { return across(f, m) || across(m, f) }) {
				want = append(want, f)
			}
		}
		if got := notAcross(slices.Clone(folds), marked); !slices.Equal(got, want) {
			t.Fatalf("of %v with markers at %v there are %v, want %v", folds, marked, got, want)
		}
	}

	var folds, marked []fold
	for i := range 100_000 {
		folds, marked = append(folds, fold{5*i + 1, 5*i + 3}), append(marked, fold{5 * i, 5*i + 4})
	}
	began := time.Now()
	if got := notAcross(folds, marked); len(got) != 100_000 {
		t.Errorf("%d folds are left", len(got))
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("it took %v", took)
	}
}

// What can be folded is found out again after a change of the text, the language or the settings.
func TestFoldsAfterChange(t *testing.T) {
	e := foldTest(t, "a.txt", "{{{\na\n}}}\n<<<\nb\nc\n>>>\n")
	want := func(want string) {
		t.Helper()
		if got := fmt.Sprint(e.folds()); got != want {
			t.Errorf("there are %s, want %s", got, want)
		}
	}
	want("[{0 2}]")
	e.folds()[0] = fold{} // which is only a copy
	want("[{0 2}]")
	feed(t, e, "ggzoox<esc>")
	want("[{0 3}]")
	e.options.Folding.Marker = [2]string{"<<<", ">>>"}
	want("[{4 7}]")
	e.view.doc.path = "a.go"
	e.view.doc.detectLanguage()
	want("[]") // it is code now
}

// A generated file can have many of what looks like markers in one line.
func TestMarkersInLongLine(t *testing.T) {
	for name, hidden := range map[string]int{"a.txt": 1, "a.js": 2} {
		began := time.Now()
		e := foldTest(t, name, "// {{{\n"+strings.Repeat("{a:{b:{c:1}}} ", 100_000)+"\n// }}}\n")
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("%s was opened in %v", name, took)
		}
		if got := e.view.Hidden(0); got != hidden {
			t.Errorf("%s has %d lines hidden, want %d", name, got, hidden)
		}
	}
}

const folding = "a\n// {{{ one\nb\n// {{{ two\nc\n// }}}\nd\n// }}}\ne\nf\n"

func foldTest(t *testing.T, name, in string) *Editor {
	t.Helper()
	project(t, name+"="+in)
	e := newTest(t, "#[|]#")
	e.options.Folding = allFolds
	e.Resize(40, 20)
	if err := e.Open(name); err != nil {
		t.Fatal(err)
	}
	e.settle()
	return e
}

func TestFolding(t *testing.T) {
	const closed, open = "a|// {{{ one+6|e|f", "a|// {{{ one|b|// {{{ two+2|d|// }}}|e|f"
	e := foldTest(t, "a.go", folding)
	wantRows(t, e, closed)
	feed(t, e, "jj") // past it
	wantAt(t, e, "a.go:9:1")
	feed(t, e, "kza")
	wantRows(t, e, open) // the one inside stays as it was
	wantAt(t, e, "a.go:2:1")
	feed(t, e, "za")
	wantRows(t, e, closed)
	feed(t, e, "zO")
	wantRows(t, e, "a|// {{{ one|b|// {{{ two|c|// }}}|d|// }}}|e|f")
	feed(t, e, "jjjzczc") // the inner one, and then the one around it
	wantRows(t, e, closed)
	wantAt(t, e, "a.go:2:1")
	feed(t, e, "zR3Gzc") // it takes the cursor along
	wantRows(t, e, "a|// {{{ one+6|e|f")
	wantAt(t, e, "a.go:2:1")
	feed(t, e, "zo")
	wantRows(t, e, "a|// {{{ one|b|// {{{ two|c|// }}}|d|// }}}|e|f")
	feed(t, e, "zMggzo")
	wantStatus(t, e, "there is no closed fold here")
	feed(t, e, "zc")
	wantStatus(t, e, "there is nothing to fold here")
	feed(t, e, "zR]z]z")
	wantAt(t, e, "a.go:4:1")
	feed(t, e, "[z")
	wantAt(t, e, "a.go:2:1")
	feed(t, e, "zc]z")
	wantStatus(t, e, "there is no other fold")

	// What goes into it opens it, but only as far as needed.
	feed(t, e, "zMgg/b<ret>")
	wantRows(t, e, open)
	feed(t, e, "zMgg/c<ret>")
	wantRows(t, e, "a|// {{{ one|b|// {{{ two|c|// }}}|d|// }}}|e|f")
	feed(t, e, "zMgg/b<esc>") // after all not
	wantRows(t, e, closed)
	feed(t, e, "7G")
	wantRows(t, e, open)

	// It is one line to select, to delete and to add lines after.
	feed(t, e, "zM2Gx")
	wantRows(t, e, closed)
	feed(t, e, "x")
	if r := e.view.sel.Primary(); e.view.doc.text.Text(r.From(), r.To()) != folding[2:len(folding)-2] {
		t.Errorf("selected is %v", r)
	}
	feed(t, e, "ggjxd")
	wantDoc(t, e, "a\ne\nf\n")
	feed(t, e, "u")
	wantDoc(t, e, folding)
	feed(t, e, "zM2Gonew<esc>")
	wantDoc(t, e, strings.Replace(folding, "\ne\n", "\nnew\ne\n", 1))
	wantRows(t, e, "a|// {{{ one+6|new|e|f")
	feed(t, e, "ugg")
	feed(t, e, "zMxy2Gp")
	wantDoc(t, e, strings.Replace(folding, "\ne\n", "\na\ne\n", 1))
	feed(t, e, "u")

	// Changes of others leave it closed and where it is.
	feed(t, e, "zMgg")
	d := e.view.doc
	change := func(changes ...edit.Change) {
		t.Helper()
		c, err := edit.NewChangeSet(d.text.Len(), changes...)
		if err != nil {
			t.Fatal(err)
		}
		e.changeWhole(d, c)
		e.settle()
	}
	at := strings.Index(folding, "b\n")
	change(edit.Change{Text: "new\n"}, edit.Change{From: at, To: at + 1, Text: "B\nB"})
	wantRows(t, e, "new|a|// {{{ one+7|e|f")
	feed(t, e, "u")
	change(edit.Change{From: 0, To: at}) // all that is before, and its first line
	if n := len(d.folded.closed); n != 1 {
		t.Errorf("%d are closed, want the inner one", n)
	}
}

func TestFoldsAndViews(t *testing.T) {
	e := foldTest(t, "a.go", folding)
	feed(t, e, "zR5G:vsplit<ret>ggzM")
	other := e.views[0]
	if other == e.view {
		other = e.views[1]
	}
	if line := e.view.doc.text.Line(e.cursor(other)); line != 1 || len(e.views) != 2 {
		t.Errorf("the cursor of the other is in line %d of it", line)
	}
	if other.Hidden(1) != 6 {
		t.Error("it is open in the other")
	}
	// The mouse goes by rows too, and opens it by the count.
	press := func(x, y int) {
		e.HandleMouse(term.MouseEvent{Action: term.MousePress, Button: term.LeftButton, X: e.view.X + e.view.Gutter + x, Y: e.view.Y + y})
	}
	press(0, 2)
	wantAt(t, e, "a.go:9:1")
	press(3, 1)
	wantRows(t, e, "a|// {{{ one+6|e|f")
	press(13, 1)
	wantRows(t, e, "a|// {{{ one|b|// {{{ two+2|d|// }}}|e|f")
}

func TestFoldScrolling(t *testing.T) {
	var sb strings.Builder
	for i := range 100 {
		fmt.Fprintf(&sb, "// {{{ %d\nx\nx\n// }}}\n", i)
	}
	e := foldTest(t, "a.go", sb.String())
	top := func(want string) {
		t.Helper()
		if got := lineText(e.view.doc, e.view.top); got != want {
			t.Errorf("at the top is %s, want %s", got, want)
		}
	}
	feed(t, e, "30j")
	wantAt(t, e, "a.go:121:1")
	h := e.view.height
	top(fmt.Sprintf("// {{{ %d", 30-h+1+scrollOff))
	feed(t, e, "zt")
	top(fmt.Sprintf("// {{{ %d", 30-scrollOff))
	feed(t, e, "zzgt")
	feed(t, e, "ggge") // into the last one, which opens
	if e.view.Hidden(396) != 0 || e.view.Hidden(392) != 3 {
		t.Error("not only the last one is open")
	}
	feed(t, e, "gg<C-f>")
	top(fmt.Sprintf("// {{{ %d", h-2-scrollOff))
	feed(t, e, "<C-b>")
	top("// {{{ 0")
}

func TestMarkFold(t *testing.T) {
	for _, c := range []struct{ name, in, keys, want string }{
		{"a.go", "a\n\tb\n\tc\nd\n", "jxxzfname<esc>", "a\n\t// {{{ name\n\tb\n\tc\n\t// }}}\nd\n"},
		{"a.css", "a\nb", "jzfx<esc>", "a\n/* {{{ x */\nb\n/* }}} */"},
		{"a.go", "a\r\nb\r\n", "zfx<esc>", "// {{{ x\r\na\r\n// }}}\r\nb\r\n"},
	} {
		e := foldTest(t, c.name, c.in)
		feed(t, e, c.keys)
		wantDoc(t, e, c.want)
		feed(t, e, "za")
		if e.view.Hidden(e.foldLine()) == 0 {
			t.Errorf("%q is no fold", c.want)
		}
		feed(t, e, "u")
		wantDoc(t, e, c.in)
	}
	// With others than those of vim, or none.
	e := foldTest(t, "a.go", "// <<< x\na\n// >>>\n")
	e.options.Folding.Marker = [2]string{"<<<", ">>>"}
	feed(t, e, "zM")
	wantRows(t, e, "// <<< x+2")
	e.options.Folding.Markers = false
	feed(t, e, "zRzM")
	wantStatus(t, e, "there is nothing to fold here")
}

func TestSyntaxFolds(t *testing.T) {
	const in = "package a\n\nfunc f(\n\ta int,\n) {\n\tif a {\n\t\tb()\n\t} else {\n\t\tc()\n\t}\n}\nvar x = y{\n\t1,\n}\n"
	e := foldTest(t, "a.go", in)
	e.options.Folding.Syntax = true
	all := rowsOf(e)
	feed(t, e, "7Gzc")
	wantRows(t, e, "package a||func f(|a int,|) {|if a {+1|} else {|c()|}|}|var x = y{|1,|}")
	feed(t, e, "jzc") // the else
	wantRows(t, e, "package a||func f(|a int,|) {|if a {+1|} else {+2|}|var x = y{|1,|}")
	feed(t, e, "zc")
	wantRows(t, e, "package a||func f(|a int,|) {+6|var x = y{|1,|}")
	feed(t, e, "zc") // all of the function, as its parameters would hide nothing more
	wantRows(t, e, "package a||func f(+8|var x = y{|1,|}")
	wantAt(t, e, "a.go:3:1")
	feed(t, e, "zc")
	wantStatus(t, e, "there is nothing to fold here")
	feed(t, e, "zO")
	wantRows(t, e, all)
	feed(t, e, "zM")
	wantRows(t, e, "package a||func f(+8|var x = y{+2")
	feed(t, e, "zR")
	wantRows(t, e, all)
	e.options.Folding.Syntax = false
	feed(t, e, "zM")
	wantStatus(t, e, "there is nothing to fold here")
}

// Folds of the grammar give way to pairs of markers that they do not go with.
func TestMarkersBeforeSyntax(t *testing.T) {
	const in = "module m;\n  // {{{ one\n  if (A) begin : a\n    always_comb\n      x = y;\n  // }}}\n  // {{{ two\n  end else begin : b\n    assign z = 1;\n  end\n  // }}}\n  // of w\n  // and more\n  wire w;\nendmodule\n"
	for _, c := range []struct {
		line        int
		first, last int // that are folded, or 0
	}{
		{1, 1, 15}, {2, 2, 6}, {3, 2, 6}, {6, 2, 6}, {7, 7, 11}, {8, 8, 10}, {11, 7, 11}, {12, 12, 13},
	} {
		e := foldTest(t, "a.sv", in)
		e.options.Folding.Syntax = true
		feed(t, e, fmt.Sprintf("zR%dGza", c.line))
		var got []fold
		for _, p := range e.view.doc.folded.closed {
			got = append(got, fold{e.view.doc.text.Line(p.from) + 1, e.view.doc.text.Line(p.to) + 1})
		}
		if want := []fold{{c.first, c.last}}; !slices.Equal(got, want) {
			t.Errorf("on line %d it folds %v, want %v", c.line, got, want)
		}
		e.options.Folding.Markers = false
		feed(t, e, "zR6Gza")
		if n := e.view.Hidden(5); c.line == 6 && n != 1 {
			t.Errorf("without markers the two comments are not one: %d", n)
		}
	}
}

// What is closed to begin with waits for the parser, and not if one types meanwhile.
func TestStartFolds(t *testing.T) {
	const in = "package a\n\n// {{{ x\nvar a = 1\n// }}}\nfunc f() {\n\tg()\n}\n"
	for _, c := range []struct {
		start StartClosed
		keys  string
		want  string
	}{
		{CloseNone, "", "package a||// {{{ x|var a = 1|// }}}|func f() {|g()|}"},
		{CloseMarkers, "", "package a||// {{{ x+2|func f() {|g()|}"},
		{CloseAll, "", "package a||// {{{ x+2|func f() {+2"},
		{CloseAll, "ix<esc>", "xpackage a||// {{{ x+2|func f() {|g()|}"},
	} {
		project(t, "a.go="+in)
		e := newTest(t, "#[|]#")
		e.options.Folding = allFolds
		e.options.Folding.Syntax, e.options.Folding.StartClosed = true, c.start
		e.Resize(40, 20)
		if err := e.Open("a.go"); err != nil {
			t.Fatal(err)
		}
		feed(t, e, c.keys)
		d := e.view.doc
		parsed{doc: d, result: d.syntax.result, tree: d.syntax.lang.Parse(d.text, nil, unchanged(d.text.Len()))}.apply(e)
		e.settle()
		wantRows(t, e, c.want)
	}
}

func TestRememberFolds(t *testing.T) {
	const in = "a\n// {{{\nb\n// }}}\nc\n// {{{\nd\n// }}}\ne\n"
	dir, file := setup(t, in)
	file += ".go"
	writeTestFile(t, file, in, 0o644)
	o := allOn
	o.Folding = allFolds
	o.Folding.Remember = true
	again := func(want string) session {
		t.Helper()
		s := start(t, dir, o, file)
		s.settle()
		wantRows(t, s.Editor, want)
		return s
	}
	s := again("a|// {{{+2|c|// {{{+2|e") // not seen before
	feed(t, s.Editor, "jzoG")
	s.close()
	s = again("a|// {{{|b|// }}}|c|// {{{+2|e")
	wantStatus(t, s.Editor, "")
	s.close()

	// The second one is found where it now is, and not the first that looks the same.
	writeTestFile(t, file, "new\n"+in, 0o644)
	s = again("new|a|// {{{|b|// }}}|c|// {{{+2|e")
	s.close()
	// One that is not what it was is open.
	writeTestFile(t, file, strings.Replace(in, "d\n", "d\nd\n", 1), 0o644)
	s = again("a|// {{{|b|// }}}|c|// {{{|d|d|// }}}|e")
	s.close()

	// None closed is remembered too, and it can be turned off.
	writeTestFile(t, file, in, 0o644)
	s = again("a|// {{{|b|// }}}|c|// {{{|d|// }}}|e")
	s.close()
	o.Folding.Remember = false
	s = again("a|// {{{+2|c|// {{{+2|e")
	feed(t, s.Editor, "zR")
	s.close()
	s = again("a|// {{{+2|c|// {{{+2|e")
	s.close()
}

// The rows above the cursor are as many as before.
func TestRestoreFoldedPosition(t *testing.T) {
	dir, file := setup(t, strings.Repeat("{{{\nx\nx\n}}}\n", 100))
	o := allOn
	o.Folding = allFolds
	o.Folding.Remember = true
	s := start(t, dir, o, file)
	feed(t, s.Editor, "50jzz")
	top, at := s.view.top, s.cursor(s.view)
	s.close()
	s = start(t, dir, o, file)
	s.settle()
	if s.view.top != top || s.cursor(s.view) != at || top != 4*(50-s.view.height/2) && top != 4*(50-(s.view.height-1)/2) {
		t.Errorf("the top is line %d and the cursor at %d, want %d and %d", s.view.top, s.cursor(s.view), top, at)
	}
	s.close()
}

func TestServerFolds(t *testing.T) {
	project(t, "go.mod=", "a.go=package a\n", "a.zz=one {\n  two\n} else {\n  three\n}\nfour\n")
	server := testServer("folds")
	e := withServers(t, server)
	e.options.Folding = allFolds
	e.options.Folding.Syntax = true
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	answer(s, "textDocument/foldingRange", `[{"startLine":0,"endLine":2,"endCharacter":0},{"startLine":2,"endLine":4},{"startLine":3,"endLine":3},{"startLine":90,"endLine":95}]`)
	feed(t, e, "zM") // it is not asked, as the grammar is to know
	wantStatus(t, e, "there is nothing to fold here")
	d := e.view.doc
	d.syntax = structure{}
	feed(t, e, "%done {<ret>  two<ret>} else {<ret>  three<ret>}<ret>four<esc>zR")
	feed(t, e, "%d")
	e.HandlePaste("one {\n  two\n} else {\n  three\n}\nfour\n")
	feed(t, e, "ggzM")
	wantRows(t, e, "one {+1|} else {+2|four")
	feed(t, e, "zR3Gzc")
	wantRows(t, e, "one {|two|} else {+2|four")
}

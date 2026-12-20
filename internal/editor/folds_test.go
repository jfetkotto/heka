package editor

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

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
		parsed{doc: d, lang: d.syntax.lang, tree: d.syntax.lang.Parse(d.text, nil, unchanged(d.text.Len()))}.apply(e)
		e.settle()
		wantRows(t, e, c.want)
	}
}

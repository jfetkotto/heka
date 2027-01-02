package editor

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// Tests write a selection into the text: #[one|]# is the primary range with
// the cursor at its end, #[|one]# has it at its start, and #(two|)# is
// another range.

func parseSel(t testing.TB, s string) (string, edit.Selection) {
	t.Helper()
	var out strings.Builder
	var ranges []edit.Range
	primary := -1
	for s != "" {
		i := strings.Index(s, "#[")
		if j := strings.Index(s, "#("); i < 0 || j >= 0 && j < i {
			i = j
		}
		if i < 0 {
			break
		}
		out.WriteString(s[:i])
		closing := "]#"
		if s[i+1] == '(' {
			closing = ")#"
		} else {
			primary = len(ranges)
		}
		s = s[i+2:]
		end := strings.Index(s, closing)
		if end < 0 {
			t.Fatalf("no %s in %q", closing, s)
		}
		body := s[:end]
		s = s[end+2:]
		from := out.Len()
		r := edit.Range{Anchor: from, Head: from + len(body) - 1}
		if strings.HasPrefix(body, "|") {
			r = r.Flip()
			body = body[1:]
		} else {
			body = strings.TrimSuffix(body, "|")
		}
		out.WriteString(body)
		ranges = append(ranges, r)
	}
	out.WriteString(s)
	if primary < 0 {
		t.Fatal("no primary range")
	}
	return out.String(), edit.Select(primary, ranges...)
}

func formatSel(s string, sel edit.Selection) string {
	var out strings.Builder
	at := 0
	for i, r := range sel.Ranges() {
		open, closing := "#(", ")#"
		if i == sel.PrimaryIndex() {
			open, closing = "#[", "]#"
		}
		out.WriteString(s[at:r.From()] + open)
		if r.Backward() {
			out.WriteString("|" + s[r.From():r.To()])
		} else {
			out.WriteString(s[r.From():r.To()] + "|")
		}
		out.WriteString(closing)
		at = r.To()
	}
	out.WriteString(s[at:])
	return out.String()
}

type fakeClipboard struct {
	text string
	err  error
}

func (c *fakeClipboard) Copy(s string) error    { c.text = s; return nil }
func (c *fakeClipboard) Waits() bool            { return false }
func (c *fakeClipboard) Paste() (string, error) { return c.text, c.err }

func newTest(t testing.TB, s string) *Editor {
	t.Helper()
	e := New(&fakeClipboard{}, nil, Options{})
	t.Cleanup(e.dropExplorer)
	now := time.Unix(0, 0)
	e.now = func() time.Time { now = now.Add(time.Minute); return now }
	txt, sel := parseSel(t, s)
	e.view.doc.text = text.New(txt)
	e.view.doc.detect()
	e.Resize(85, 21)
	e.setSelection(e.view, sel)
	return e
}

// feed types keys: characters as they are, and others as <esc> or <C-w>.
func feed(t testing.TB, e *Editor, keys string) {
	t.Helper()
	for keys != "" {
		name := keys[:len(string([]rune(keys)[0]))]
		keys = keys[len(name):]
		if name == "<" {
			if end := strings.Index(keys, ">"); end > 0 {
				name, keys = keys[:end], keys[end+1:]
			}
		}
		if name == "lt" {
			name = "<"
		}
		if name == " " {
			name = "space"
		}
		k, err := term.ParseKey(name)
		if err != nil {
			t.Fatal(err)
		}
		ev := term.KeyEvent{Key: k}
		if k.Mod == 0 && k.Code >= ' ' && k.Code < term.KeyUp && k.Code != term.KeyBackspace {
			ev.Text = string(k.Code)
		}
		e.HandleKey(ev)
	}
}

func shown(e *Editor) string { return formatSel(e.view.doc.text.String(), e.view.sel) }

func TestKeysOnText(t *testing.T) {
	for _, c := range []struct{ name, in, keys, want string }{
		{"right", "#[a|]#bc", "l", "a#[b|]#c"},
		{"right, counted", "#[a|]#bcd", "2l", "ab#[c|]#d"},
		{"right onto the line end", "a#[b|]#\nc", "l", "ab#[\n|]#c"},
		{"left over a wide character", "漢#[b|]#", "h", "#[漢|]#b"},
		{"left over a joined character", "e\u0301#[b|]#", "h", "#[e\u0301|]#b"},
		{"down keeps the column", "abc#[d|]#\nx\nabcdef", "jj", "abcd\nx\nabc#[d|]#ef"},
		{"down then right forgets it", "abc#[d|]#\nxy\nabcdef", "jhj", "abcd\nxy\na#[b|]#cdef"},
		{"down by display column", "\tx#[y|]#z\nabcdefgh", "j", "\txyz\nabcde#[f|]#gh"},
		{"down past the end", "a#[b|]#", "5j", "a#[b|]#"},

		{"w", "#[f|]#oo bar", "w", "#[foo |]#bar"},
		{"w twice", "#[f|]#oo bar baz", "ww", "foo #[bar |]#baz"},
		{"w counted", "#[f|]#oo bar baz", "2w", "foo #[bar |]#baz"},
		{"w to punctuation", "#[f|]#oo.bar", "w", "#[foo|]#.bar"},
		{"w over a line end", "fo#[o|]#\nbar baz", "w", "foo\n#[bar |]#baz"},
		{"w at the end", "foo #[b|]#ar", "w", "foo #[bar|]#"},
		{"W", "#[f|]#oo.bar baz", "W", "#[foo.bar |]#baz"},
		{"e", "#[f|]#oo bar", "e", "#[foo|]# bar"},
		{"e twice", "#[f|]#oo bar", "ee", "foo#[ bar|]#"},
		{"b", "foo ba#[r|]#", "b", "foo #[|bar]#"},
		{"b twice", "foo ba#[r|]#", "bb", "#[|foo ]#bar"},
		{"extend w", "#[f|]#oo bar baz", "vww", "#[foo bar |]#baz"},
		// This emoji ends with U+FE0F, which is a mark, as the accents of letters are.
		{"w to an emoji", "#[I|]# ❤️ Go", "w", "#[I |]#❤️ Go"},
		{"w over an emoji", "#[I|]# ❤️ Go", "ww", "I #[❤️ |]#Go"},
		{"e over an emoji", "I#[ |]#❤️ Go", "e", "I#[ ❤️|]# Go"},
		{"b over an emoji", "I ❤️ #[G|]#o", "b", "I #[|❤️ ]#Go"},
		{"w after an emoji", "#[❤️|]#Go x", "w", "❤️#[Go |]#x"},
		{"inside an emoji", "I #[❤️|]#Go", "miw", "I #[❤️|]#Go"},
		{"around an emoji", "I #[❤️|]# Go", "maw", "I #[❤️ |]#Go"},
		{"inside a word with accents", "a be\u0301#[c|]#e\u0301! d", "miw", "a #[be\u0301ce\u0301|]#! d"},
		{"f", "#[f|]#oo(bar)", "f)", "#[foo(bar)|]#"},
		{"t", "#[f|]#oo(bar)", "t)", "#[foo(bar|]#)"},
		{"F", "foo(ba#[r|]#)", "F(", "foo#[|(bar]#)"},
		{"T", "foo(ba#[r|]#)", "T(", "foo(#[|bar]#)"},
		{"f counted", "#[a|]#xbxcx", "2fx", "#[axbx|]#cx"},
		{"f finds nothing", "#[a|]#bc", "fz", "#[a|]#bc"},
		{"t again moves on", "#[a|]#.b.c", "t.<A-.>", "#[a.b|]#.c"},
		{"f a line end", "#[a|]#b\nc", "f<ret>", "#[ab\n|]#c"},
		{"gh gl", "  a#[b|]#c\n", "gl", "  ab#[c|]#\n"},
		{"gh", "  a#[b|]#c\n", "gh", "#[ |]# abc\n"},
		{"gs", "  a#[b|]#c\n", "gs", "  #[a|]#bc\n"},
		{"ge skips the empty last line", "#[a|]#\nb\n", "ge", "a\n#[b|]#\n"},
		{"gg counted", "a\nb\n#[c|]#", "2gg", "a\n#[b|]#\nc"},
		{"G", "#[a|]#\nb\nc", "3G", "a\nb\n#[c|]#"},
		{"paragraph", "#[a|]#\nb\n\nc\n", "]p", "#[a\nb\n\n|]#c\n"},
		{"paragraph back", "a\n\nb\nc#[d|]#\n", "[p", "a\n\n#[|b\nc]#d\n"},
		{"paragraph selecting", "a#[|b]#c\n\nd\n", "v]p", "a#[bc\n\n|]#d\n"},
		{"paragraph selecting back", "a\n\nb\nc#[d|]#e\n", "v[p", "a\n\n#[|b\ncd]#e\n"},
		{"paragraph selecting back and on", "a\n\nb\n\nc#[d|]#\n", "v[p[p]p", "a\n\nb\n\n#[|cd]#\n"},
		{"paragraph selecting to where it began", "a\n\n#[b|]#c\n", "vl[p", "a\n\n#[b|]#c\n"},

		{"extend right", "#[a|]#bcd", "vll", "#[abc|]#d"},
		{"extend back past the anchor", "ab#[c|]#d", "vhh", "#[|abc]#d"},
		{"x", "a\nb#[c|]#d\ne", "x", "a\n#[bcd\n|]#e"},
		{"x twice", "#[a|]#\nb\nc", "xx", "#[a\nb\n|]#c"},
		{"x counted", "#[a|]#\nb\nc\nd", "3x", "#[a\nb\nc\n|]#d"},
		{"x on the last line", "a\n#[b|]#c", "xx", "a\n#[bc|]#"},
		{"X", "a#[b\nc|]#d\ne", "X", "#[ab\ncd\n|]#e"},
		{"select all", "a#[b|]#c\n", "%", "#[abc\n|]#"},
		{"select regex", "#[one two|]#", "s\\w+<ret>", "#[one|]# #(two|)#"},
		{"select cancelled", "#[one two|]#", "s\\w<esc>", "#[one two|]#"},
		{"select nothing", "#[one two|]#", "sx<ret>", "#[one two|]#"},
		{"split", "#[a,b,c|]#", "S,<ret>", "#[a|]#,#(b|)#,#(c|)#"},
		{"split lines", "#[a\n\nb\n|]#", "<A-s>", "#[a|]#\n\n#(b|)#\n"},
		{"copy down", "ab#[c|]#\nx\nabcd", "C", "ab#(c|)#\nx\nab#[c|]#d"},
		{"copy up", "abc\na#[b|]#", "<A-C>", "a#[b|]#c\na#(b|)#"},
		{"keep primary", "#(a|)#b#[c|]#", ",", "ab#[c|]#"},
		{"remove primary", "#(a|)#b#[c|]#", "<A-,>", "#[a|]#bc"},
		{"collapse", "a#[bc|]#d", ";", "ab#[c|]#d"},
		{"flip", "a#[bc|]#d", "<A-;>", "a#[|bc]#d"},
		{"forward", "a#[|bc]#d", "<A-:>", "a#[bc|]#d"},
		{"rotate", "#[a|]#b#(c|)#", ")", "#(a|)#b#[c|]#"},
		{"trim", "a#[ b |]#c", "_", "a #[b|]# c"},
		{"motions merge cursors", "#(a|)##[b|]#c", "gh", "#[a|]#bc"},

		{"d", "a#[bc|]#d", "d", "a#[d|]#"},
		{"d many", "#(a|)#x#[b|]#y", "d", "#(x|)##[y|]#"},
		{"d last", "a#[b|]#", "d", "a#[|]#"},
		{"d on nothing", "#[|]#", "d", "#[|]#"},
		{"i", "a#[bc|]#d", "iX<esc>", "aX#[|bc]#d"},
		{"a", "a#[bc|]#d", "aX<esc>", "a#[bcX|]#d"},
		{"a at the end", "#[a|]#", "ab<esc>", "#[ab|]#"},
		{"i at many", "#(a|)# #[b|]#", "iX<esc>", "X#(|a)# X#[|b]#"},
		{"a at neighbours", "#(a|)##[b|]#", "aX<esc>", "#(aX|)##[bX|]#"},
		{"I", "  a#[b|]#c", "IX<esc>", "  X#[a|]#bc"},
		{"A", "#[a|]#bc\nd", "AX<esc>", "abcX#[\n|]#d"},
		{"o copies the indent", "\ta#[b|]#\nc", "oX<esc>", "\tab\n\tX#[\n|]#c"},
		{"O", "\ta#[b|]#\nc", "OX<esc>", "\tX#[\n|]#\tab\nc"},
		{"o at the end", "#[a|]#", "oX<esc>", "a\nX#[|]#"},
		{"o with a selected line", "#[a\n|]#b", "oX<esc>", "a\nX#[\n|]#b"},
		{"c", "a#[bc|]#d", "cX<esc>", "aX#[d|]#"},
		{"c of whole lines", "\ta#[|]#\nb", "xcX<esc>", "\tX#[\n|]#b"},
		{"c of part of a line", "a#[b\n|]#c", "cX<esc>", "aX#[c|]#"},
		{"y p", "#[ab|]#c", "yp", "ab#[ab|]#c"},
		{"y P", "a#[bc|]#", "yP", "a#[bc|]#bc"},
		{"p counted", "#[a|]#b", "y3p", "a#[aaa|]#b"},
		{"y p of lines", "a#[b|]#\nc", "xyp", "ab\n#[ab\n|]#c"},
		{"y P of lines", "a\nb#[c|]#", "kxyjP", "a\n#[a\n|]#bc"},
		{"y p of a last line with no end", "a\n#[b|]#", "xyp", "a\nb\n#[b|]#"},
		{"y P of it", "a\n#[b|]#", "Xy2P", "a\n#[b\nb\n|]#b"},
		{"d P of it", "a\n#[b|]#", "xdkP", "#[b\n|]#a\n"},
		{"y p of all in it", "a\n#[b|]#", "xkjyp", "a\nb#[b|]#"},
		{"p of a line after one with no end", "a\nb#[c|]#", "ggxyjp", "a\nbc\n#[a|]#"},
		{"p of many", "#(a|)# #[b|]#", "yp", "a#(a|)# b#[b|]#"},
		{"p of fewer than ranges", "#[x|]# a a", "y%sa<ret>p", "x a#[x|]# a#(x|)#"},
		{"R", "#[ab|]# cd", "yeeR", "ab#[ab|]#"},
		{"d yanks", "#[a|]#bc", "dp", "b#[a|]#c"},
		{"A-d does not", "#[a|]#bc", "y<A-d>l<A-d>p", "b#[a|]#"},
		{"a named register", "#[a|]#b", "\"qyl\"_dh\"qp", "a#[a|]#"},
		{"clipboard", "#[a|]#b", "<space>yl<space>p", "ab#[a|]#"},
		{"r", "a#[bc\nd|]#e", "rx", "a#[xx\nx|]#e"},
		{"r with a line end", "a#[b|]#c", "r<ret>", "a#[\n|]#c"},
		{"~", "#[aBé|]#", "~", "#[AbÉ|]#"},
		{"lower", "#[ABC|]#", "`", "#[abc|]#"},
		{"upper", "#[|abc]#", "<A-`>", "#[|ABC]#"},
		{"unindent tabs", "\t\t#[a|]#", "<lt>", "\t#[a|]#"},
		{"J", "#[a|]#\n  b\nc", "J", "#[a|]# b\nc"},
		{"J of a selection", "#[a\nb\nc|]#", "J", "#[a b c|]#"},
		{"J over blank lines", "#[a\n\n  \n  b\nc|]#", "J", "#[a b c|]#"},
		{"J with blank lines at the end", "#[a\n\n\n|]#b", "J", "#[a\n|]#b"},
		{"J from a blank line", "#[\n\na|]#", "J", "#[a|]#"},
		{"J of two ranges", "#[a|]#\n#(\n|)#b\nc", "J", "#[a|]# #(b|)#\nc"},
		{"J on the last line", "a\n#[b|]#\n", "J", "a\n#[b|]#\n"},

		{"u", "#[a|]#bc", "du", "#[a|]#bc"},
		{"U", "#[a|]#bc", "duU", "#[b|]#c"},
		{"u counted", "#[a|]#bcd", "ddd2u", "#[b|]#cd"},
		{"insert is one undo", "#[a|]#", "ixyz<esc>u", "#[|a]#"},
		{"change is one undo", "#[ab|]#c", "cxyz<esc>u", "#[ab|]#c"},
		{"earlier goes to another branch", "#[a|]#bcd", "dulld<A-u>", "#[b|]#cd"},

		{"search", "#[a|]# foo bar foo", "/foo<ret>", "a #[foo|]# bar foo"},
		{"search again", "#[a|]# foo bar foo", "/foo<ret>n", "a foo bar #[foo|]#"},
		{"search goes round", "#[a|]# foo bar foo", "/foo<ret>nn", "a #[foo|]# bar foo"},
		{"search back", "foo #[a|]# foo", "?foo<ret>", "#[foo|]# a foo"},
		{"N", "#[a|]# foo bar foo", "/foo<ret>N", "a foo bar #[foo|]#"},
		{"search shows as typed, and is cancelled", "#[a|]# foo", "/foo<esc>", "#[a|]# foo"},
		{"search with no match", "#[a|]# foo", "/x<ret>", "#[a|]# foo"},
		{"search ignores case", "#[a|]# FOO", "/foo<ret>", "a #[FOO|]#"},
		{"search with upper case", "#[a|]# foo Foo", "/Foo<ret>", "a foo #[Foo|]#"},
		{"search adds in select mode", "#[f|]#oo foo foo", "/foo<ret>vn", "foo #(foo|)# #[foo|]#"},
		{"search sees line starts", "#[a|]#b b\nb", "/^b<ret>", "ab b\n#[b|]#"},
		{"search for the selection", "#[a.b|]# axb a.b", "*n", "a.b axb #[a.b|]#"},
		{"goto line", "#[a|]#\nb\nc", ":2<ret>", "a\n#[b|]#\nc"},
	} {
		e := newTest(t, c.in)
		feed(t, e, c.keys)
		if got := shown(e); got != c.want {
			msg, _ := e.Status()
			t.Errorf("%s: %q on %q\n got %q\nwant %q  %s", c.name, c.keys, c.in, got, c.want, msg)
		}
	}
}

func TestInsertMode(t *testing.T) {
	for _, c := range []struct{ name, in, keys, want string }{
		{"typing", "#[|]#", "ihello", "hello#[|]#"},
		{"newline copies the indent", "\tab#[c|]#", "i<ret>X", "\tab\n\tX#[|c]#"},
		{"newline on an indented empty line", "\ta#[b|]#", "o<ret>X", "\tab\n\n\tX#[|]#"},
		{"tab", "#[a|]#", "i<tab>", "\t#[|a]#"},
		{"backspace", "ab#[c|]#", "i<backspace>", "a#[|c]#"},
		{"backspace into an appended range", "a#[bc|]#d", "a<backspace><backspace><backspace>", "#[|]#d"},
		{"backspace at the start", "#[a|]#", "i<backspace>", "#[|a]#"},
		{"backspace joins lines", "a\r\n#[b|]#", "i<backspace>", "a#[|b]#"},
		{"backspace takes a level of spaces", "a\n    b\n        #[c|]#", "i<backspace>", "a\n    b\n    #[|c]#"},
		{"del", "a#[b|]#c", "i<del>", "a#[|]#c"},
		{"C-w", "foo bar #[x|]#", "i<C-w>", "foo #[|x]#"},
		{"C-w at a line start", "a\n#[b|]#", "i<C-w>", "a#[|b]#"},
		{"C-w after an emoji", "a ❤️#[b|]#", "i<C-w>", "a #[|b]#"},
		{"C-u", "\tfoo #[x|]#", "i<C-u>", "#[|x]#"},
		{"C-k", "a#[b|]#c\nd", "i<C-k>", "a#[|]#\nd"},
		{"A-d", "a#[b|]#c d", "i<A-d>", "a#[|]# d"},
		{"arrows", "a#[b|]#c", "i<left>X<right>Y", "XaY#[|]#bc"},
		{"many cursors", "#(a|)#\n#[b|]#", "ix<ret>", "x\n#(|a)#\nx\n#[|b]#"},
		{"neighbours delete once", "a#(b|)##[c|]#", "i<C-u>", "#[|c]#"},
		{"a register", "#[ab|]#", "yi<C-r>\"", "ab#[|ab]#"},
		{"command keys are text", "#[|]#", "idw:q5", "dw:q5#[|]#"},
	} {
		e := newTest(t, c.in)
		feed(t, e, c.keys)
		if e.Mode() != Insert {
			t.Errorf("%s: left insert mode", c.name)
		}
		if got := shown(e); got != c.want {
			t.Errorf("%s: %q on %q\n got %q\nwant %q", c.name, c.keys, c.in, got, c.want)
		}
	}
}

// > cannot be written in the keys above.
func TestIndent(t *testing.T) {
	gt := term.KeyEvent{Key: term.Key{Code: '>'}, Text: ">"}
	e := newTest(t, "#[a\n\nb|]#\nc")
	e.HandleKey(gt)
	if got, want := shown(e), "\t#[a\n\n\tb|]#\nc"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	e = newTest(t, "x\n  y\n  z\n#[a|]#")
	e.HandleKey(gt)
	feed(t, e, "k<lt>")
	if got, want := e.view.doc.text.String(), "x\n  y\nz\n  a"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestCRLF(t *testing.T) {
	e := newTest(t, "a#[b|]#\r\nc\r\n")
	feed(t, e, "oX<ret>Y<esc>xyp")
	if got, want := e.view.doc.text.String(), "ab\r\nX\r\nY\r\nY\r\nc\r\n"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	e.HandlePaste("p\nq")
	if strings.Contains(strings.ReplaceAll(e.view.doc.text.String(), "\r\n", ""), "\n") {
		t.Errorf("a plain line end in %q", e.view.doc.text)
	}
}

func TestPaste(t *testing.T) {
	e := newTest(t, "#[a|]#b")
	e.HandlePaste("dd")
	if got, want := shown(e), "a#[dd|]#b"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	feed(t, e, "i")
	e.HandlePaste("x\ny")
	if got, want := shown(e), "ax\ny#[|dd]#b"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	feed(t, e, "<esc>/")
	e.HandlePaste("d\n")
	if line, at := e.Prompt().Line(); line != "d " || at != 2 {
		t.Errorf("prompt has %q %d", line, at)
	}
}

func TestClipboardRegister(t *testing.T) {
	clip := &fakeClipboard{}
	e := newTest(t, "#(a|)# #[b|]#")
	e.registers.clip = clip
	feed(t, e, "<space>y")
	if clip.text != "a\nb" {
		t.Errorf("clipboard has %q", clip.text)
	}
	feed(t, e, "<space>p")
	if got, want := shown(e), "a#(a|)# b#[b|]#"; got != want {
		t.Errorf("its own values: %q, want %q", got, want)
	}
	clip.text = "Z"
	feed(t, e, "<space>R")
	if got, want := shown(e), "a#(Z|)# b#[Z|]#"; got != want {
		t.Errorf("from elsewhere: %q, want %q", got, want)
	}
	// Over ssh the clipboard cannot be read, so it is what was yanked here.
	clip.err = errors.New("no")
	feed(t, e, "<space>R")
	if got, want := shown(e), "a#(a|)# b#[b|]#"; got != want {
		t.Errorf("unreadable: %q, want %q", got, want)
	}
}

func TestPrompt(t *testing.T) {
	e := newTest(t, "#[a|]#")
	for _, c := range []struct {
		keys, line string
		at         int
	}{
		{":foo bar", "foo bar", 7},
		{"<C-w>", "foo ", 4},
		{"x<left>Y", "foo Yx", 5},
		{"<home>é<del>", "éoo Yx", 2},
		{"<C-k>", "é", 2},
		{"<backspace>", "", 0},
		{"a ❤️", "a ❤️", 8},
		{"<C-w>", "a ", 2},
		{"<C-u>", "", 0},
	} {
		feed(t, e, c.keys)
		if line, at := e.Prompt().Line(); line != c.line || at != c.at {
			t.Errorf("after %q: %q %d, want %q %d", c.keys, line, at, c.line, c.at)
		}
	}
	feed(t, e, "<backspace>")
	if e.Prompt() != nil {
		t.Error("backspace on an empty prompt did not leave it")
	}
	feed(t, e, ":1<ret>:bad<ret>:new<up><up>")
	if line, _ := e.Prompt().Line(); line != "1" {
		t.Errorf("history gives %q", line)
	}
	feed(t, e, "<down><down>")
	if line, _ := e.Prompt().Line(); line != "new" {
		t.Errorf("back from history is %q", line)
	}
}

func TestErrors(t *testing.T) {
	for _, keys := range []string{":bad<ret>", ":e!<ret>", "/(<ret>", "n", "sx<ret>", ":w<ret>", ":earlier x<ret>", "ga", ":reload<ret>"} {
		e := newTest(t, "#[a|]#")
		feed(t, e, keys)
		if msg, isErr := e.Status(); !isErr || msg == "" {
			t.Errorf("%s: no error, but %q", keys, msg)
		}
		feed(t, e, "l")
		if msg, _ := e.Status(); msg != "" {
			t.Errorf("%s: the message stays: %q", keys, msg)
		}
	}
}

// Of several mistakes in the settings each is told, in the one line that there is.
func TestSeveralErrors(t *testing.T) {
	e := newTest(t, "#[a|]#")
	e.Fail(errors.Join(errors.New("config.toml:1: no"), errors.New("languages.toml:2: no\n\n  nor this\n")))
	wantError(t, e, "config.toml:1: no; languages.toml:2: no; nor this")
	e.Fail(errors.New(" as it is "))
	wantError(t, e, " as it is ")

	e = configTest(t, "[*]\nindent_size=much\ntab_width=more\n", "a=a\n")
	feed(t, e, ":open a<ret>")
	wantError(t, e, "indent_size is a number")
	wantError(t, e, "; ")
	if m, _ := e.Status(); strings.Contains(m, "\n") {
		t.Errorf("there are several lines in %q", m)
	}
}

func TestPending(t *testing.T) {
	e := newTest(t, "#[a|]#")
	feed(t, e, "12g")
	if got := e.Pending(); got != "12g" {
		t.Errorf("pending is %q", got)
	}
	feed(t, e, "<esc>")
	if got := e.Pending(); got != "" {
		t.Errorf("pending is %q after escape", got)
	}
	feed(t, e, "3f")
	if got := e.Pending(); got != "3f" {
		t.Errorf("pending is %q", got)
	}
}

func TestScrolling(t *testing.T) {
	var sb strings.Builder
	for range 100 {
		sb.WriteString("line\n")
	}
	e := newTest(t, "#[l|]#ine\n"+sb.String())
	check := func(keys string, top, line int) {
		t.Helper()
		feed(t, e, keys)
		if got := e.view.doc.text.Line(e.cursor(e.view)); e.view.top != top || got != line {
			t.Errorf("after %s: top %d, line %d, want %d and %d", keys, e.view.top, got, top, line)
		}
	}
	check("14j", 0, 14)
	check("j", 1, 15)
	check("<C-d>", 11, 25)
	check("<C-u>", 1, 15)
	check("zt", 10, 15) // as near the top as the margin lets it
	check("zz", 5, 15)
	check("zj", 6, 15)
	check("5zj", 11, 16) // pushed along by the margin
	check("ge", 86, 100)
	check("gg", 0, 0)
	e.Resize(85, 4)
	check("2j", 1, 2)
	e.Resize(85, 2)
	check("j", 3, 3)
}

func TestHorizontalScroll(t *testing.T) {
	e := newTest(t, "#[0|]#"+strings.Repeat("0123456789", 30))
	feed(t, e, "gl")
	col := Column(e.view.doc.text, e.cursor(e.view), tabWidth)
	if e.view.left > col || col >= e.view.left+80 {
		t.Errorf("column %d is not in sight from %d", col, e.view.left)
	}
	feed(t, e, "gh")
	if e.view.left != 0 {
		t.Errorf("left is %d at the line start", e.view.left)
	}
}

// Whatever is typed, nothing may panic or leave the state inconsistent.
func FuzzKeys(f *testing.F) {
	f.Add("one two\n\tthree\r\n漢字 é\n", "wdp%s\\w<ret>cX<esc>uu")
	f.Add("a\n\nb", "xyP<A-u>J>C,;<A-s>")
	f.Add("a\nb\nc\n", "<C-w>v<C-w>sjix<esc><C-w>h%d<C-w>w<C-w>q<C-w>vu<C-w>o")
	f.Add("", "oa<ret>b<esc>%dPiz<C-w><C-u><C-k>")
	f.Add("package a\n\n// b\nfunc c(d int, e string) { f(\"g\", []int{1}) }\n", "]fmifx<A-o><A-o><A-i>mambma\"d]amaadmmu[f<A-n>vmm]c2mi{")
	f.Add("# a\n\n- b `c`\n\n```go\nfunc d() {}\n```\n", "]fmifmaf<A-o>ms(Cmr([md[2md{vwms\"mrm<d]cmipmapmiwmaW[e<C-c>x<C-c>%<C-c><C-c>")
	f.Add("package a\n\nfunc c() {\n\tx({})\n}\n", "jjo}<ret>{<ret>case 1:<ret>}<esc>O)<esc>%C<A-s>a{<ret>}:")
	f.Add("a -1 0x0f 8'b01_1 99", "<C-a>w9<C-x>w<C-a>%<A-s><C-x>C<C-a>")
	f.Add("a b\nc d\ne f\n", "Qwcx<esc>Q3q..wi(<ret><esc>\"aQ.q\"aqjQ\"aq2.u.")
	f.Add("a\nb", "d<space>fa<C-n><pagedown><ret><C-v><esc>pQ<space>Fb<esc>xQq")
	f.Add("ab\ncd", "l<space>?delete_sel<ret>.<space>?find_char<ret>dQ<space>?vspl<ret>Qq<space>?:theme<ret>x<esc>")
	f.Add("ab", "x<space>/a(<backspace>b<down><ret><esc>Q<space>/[<esc>Qq")
	f.Add("a\nb\nc\n", "Majx'aGgg<C-o><C-i><C-o>d:new<ret><space>j<down><C-v><C-o>MbJ<C-s><space>m<C-x><C-x><ret>%d<C-o>'a")
	f.Add("one two 漢字 a_b\n\tc dd\n", "gwabdgwAcvgwaagw<esc>gw1<C-o>gwaxgwa<C-w>")
	f.Add("", "e") // the explorer gives u another meaning
	empty := f.TempDir()
	f.Fuzz(func(t *testing.T, s, keys string) {
		if len(keys) > 200 || len(s) > 500 {
			t.Skip()
		}
		t.Chdir(empty) // for a picker to find nothing to open
		e := newTest(t, "#[|]#")
		e.options.AutoPairs = len(s)%2 == 0
		e.options.ContinueComments = len(s)%3 == 0
		e.ShowStart() // shows if there is no text
		e.view.doc.text = text.New(s)
		switch {
		case strings.HasPrefix(s, "package"):
			e.view.doc.syntax = structure{lang: syntax.Lookup("go"), asked: -1}
		case strings.HasPrefix(s, "#"):
			e.view.doc.syntax = structure{lang: syntax.Lookup("markdown"), asked: -1}
		}
		for _, k := range splitKeys(keys) {
			if strings.HasPrefix(k.String(), "C-z") || e.prompt != nil && e.prompt.Label == ":" && k.Code == term.KeyEnter {
				continue // would write files
			}
			e.HandleKey(k)
			checkViews(t, e)
		}
		e.closePicker()
		for e.prompt != nil {
			e.HandleKey(term.KeyEvent{Key: term.Key{Code: term.KeyEscape}})
		}
		e.HandleKey(term.KeyEvent{Key: term.Key{Code: term.KeyEscape}}) // or space would make the u another command
		e.closePicker()
		e.mode = Normal
		e.leavePanels()
		// Even a large count cannot leave more undo steps than revisions.
		// Fail promptly if a key is still being handled by another mode.
		for range e.view.doc.history.Len() + 1 {
			e.HandleKey(term.KeyEvent{Key: term.Key{Code: 'u'}, Text: "u"})
			if e.status == "there is nothing to undo" {
				break
			}
		}
		if e.status != "there is nothing to undo" {
			t.Fatalf("undo never reached the start of the history: %q", e.status)
		}
		if got := e.view.doc.text.String(); got != s {
			t.Fatalf("undoing all gives %q, want %q", got, s)
		}
	})
}

// splitKeys reads keys as feed does, but takes anything.
func splitKeys(s string) []term.KeyEvent {
	var out []term.KeyEvent
	for s != "" {
		if s[0] == '<' {
			if name, rest, ok := strings.Cut(s[1:], ">"); ok {
				if k, err := term.ParseKey(name); err == nil {
					out, s = append(out, term.KeyEvent{Key: k}), rest
					continue
				}
			}
		}
		c := []rune(s)[0]
		s = strings.TrimPrefix(s[1:], string(c)[1:])
		if c >= ' ' && c != 0x7f && c < 0xd800 {
			out = append(out, term.KeyEvent{Key: term.Key{Code: c}, Text: string(c)})
		}
	}
	return out
}

func TestKeymapCommandsAreUsed(t *testing.T) {
	bound := map[string]bool{}
	var walk func(n *keyNode)
	walk = func(n *keyNode) {
		if n.command != nil {
			bound[n.command.Name] = true
		}
		for _, next := range n.next {
			walk(next)
		}
	}
	for _, n := range defaultKeymap() {
		walk(n)
	}
	for _, name := range explorerKeys {
		bound[name] = true
	}
	for _, c := range commandList {
		if !bound[c.Name] {
			t.Errorf("no key runs %s", c.Name)
		}
		if c.Doc == "" {
			t.Errorf("%s has no description", c.Name)
		}
	}
}

// What was copied somewhere else gets the line ends of the text that it goes in.
// No key adds far more than there was, also without a count.
func TestTooMuchAdded(t *testing.T) {
	long := strings.Repeat("y", 1<<20)
	places := "#[" + long + "|]#" + strings.Repeat("x\n", 100)
	for _, c := range []struct{ name, in, keys string }{
		{"with a count", "#[" + long + "|]#\n", "y100p"},
		{"at many places", places, "y%sx<ret>p"},
		{"in place of many", places, "y%sx<ret>R"},
		{"a register while typing", places, "y%sx<ret>i<C-r>\""},
		{"align with a long line", "#[|]#" + strings.Repeat("x =\n", 100) + long + " =\n", "%s=<ret>&"},
		{"a long indentation", "#[" + strings.Repeat(" ", 1<<20) + "a" + strings.Repeat(" b", 100) + "|]#\n", "gq"},
	} {
		e := newTest(t, c.in)
		was := e.view.doc.text
		feed(t, e, c.keys)
		wantError(t, e, "more than 64 MB")
		if e.view.doc.text != was {
			t.Errorf("%s: the text has changed, by %d bytes", c.name, e.view.doc.text.Len()-was.Len())
		}
	}

	// What was yanked can always go in as it was.
	e, half := newTest(t, "#[x|]#x\nx\n"), strings.Repeat("y", maxAdded/2+1)
	feed(t, e, "%sx<ret>")
	for n, want := range map[int]bool{1: false, 2: false, 3: true, 4: true} {
		if got := e.fits(slices.Repeat([]string{half}, n), 1); got != want {
			t.Errorf("%d values that are long can go in at 3 places: %v, want %v", n, got, want)
		}
	}
}

func TestPasteLineEnds(t *testing.T) {
	for _, c := range []struct{ name, in, clip, keys, want string }{
		{"after", "#[a|]#\nb\n", "x\r\ny\r\n", `"+p`, "a\nx\ny\nb\n"},
		{"into crlf", "#[a|]#\r\nb\r\n", "x\ny\n", `"+p`, "a\r\nx\r\ny\r\nb\r\n"},
		{"before", "#[a|]#\nb\n", "x\r\n", `"+P`, "x\na\nb\n"},
		{"over", "#[a|]#\nb\n", "x\r\ny", `"+R`, "x\ny\nb\n"},
		{"while inserting", "#[a|]#\nb\n", "x\r\ny", "i<C-r>+", "x\nya\nb\n"},
		{"after the last line", "#[a|]#\r\nb", "x\n", `j"+p`, "a\r\nb\r\nx"},
	} {
		e := newTest(t, c.in)
		e.registers.clip.(*fakeClipboard).text = c.clip
		feed(t, e, c.keys)
		if got := e.view.doc.text.String(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	e := newTest(t, "#[a|]#\nb\n")
	e.HandlePaste("x\r\ny\r\n")
	if got := e.view.doc.text.String(); got != "a\nx\ny\nb\n" {
		t.Errorf("a paste of the terminal gives %q", got)
	}
}

func TestPasteLinesAndParts(t *testing.T) {
	// One of them is a whole line, and the other is not.
	e := newTest(t, "#[one\n|]##(two|)#\nthree\n")
	feed(t, e, "yp")
	if got, want := e.view.doc.text.String(), "one\none\ntwo\ntwo\nthree\n"; got != want {
		t.Errorf("%q, want %q", got, want)
	}

	// Lines on the clipboard have nothing between them.
	e = newTest(t, "#[a\n|]#b\n#(c\n|)#d")
	feed(t, e, `"+y`)
	clip := e.registers.clip.(*fakeClipboard)
	if clip.text != "a\nc\n" {
		t.Errorf("the clipboard has %q", clip.text)
	}
	feed(t, e, `"+p`) // and are still known one by one
	if got, want := e.view.doc.text.String(), "a\na\nb\nc\nc\nd"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

// The key fuzzer and editor tests can leave a live watcher even when a
// panel no longer has focus. Each test must stop it before the next input.
func TestExplorerWatcherCleanup(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"keys", "file"} {
		var w *dirWatcher
		t.Run(name, func(t *testing.T) {
			var e *Editor
			if name == "keys" {
				e = newTest(t, "#[|]#")
				e.ShowStart()
				feed(t, e, "e")
			} else {
				e = openTest(t)
				feed(t, e, " e")
			}
			e.leavePanels()
			w = e.explorer.watch
		})
		if w.ctx.Err() == nil {
			w.stop()
			t.Errorf("%s left its watcher running", name)
		}
	}
}

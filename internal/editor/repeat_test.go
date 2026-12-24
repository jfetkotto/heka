package editor

import (
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/term"
)

func TestRepeat(t *testing.T) {
	for _, c := range []struct{ name, in, keys, want string }{
		{"insert", "#[a|]# b c", "ix<esc>ww.", "xa x#[|b ]#c"},
		{"delete", "#[a|]#bcd", "d.", "#[c|]#d"},
		{"change", "#[a|]# b", "cxy<esc>w.", "xy xy#[|]#"},
		{"with a count", "#[a|]#bcdef", "d3.", "#[e|]#f"},
		{"of a count", "#[a|]#\nb\n", "2>jgh.", "\t\ta\n\t\t#[b|]#\n"},
		{"open line", "#[a|]#\n", "ob<esc>.", "a\nb\nb#[\n|]#"},
		{"replace", "#[a|]#b", "rxl.", "x#[x|]#"},
		{"with a register", "#[a|]#b", "y\"_d.", "#[|]#"},
		{"moves are no change", "#[a|]#bcd", "dlh.", "#[c|]#d"},
		{"not undo", "#[a|]#bcd", "du.", "#[b|]#cd"},
		{"surround", "#[a|]# b", "ms(;gl.", "(a) #[(b)|]#"},
		{"keys in insert mode", "#[a|]#b\ncd\n", "ix<right>y<esc>jgh.", "xayb\nxcy#[d|]#\n"},
		{"nothing yet", "#[a|]#b", ".", "#[a|]#b"},
		{"what changed nothing here", "#[ab|]#1a", "dv~l.", "1#[A|]#"},
		{"given up", "#[a|]#bcd", "dr<esc>.", "#[c|]#d"},

		{"macro", "#[a|]#\nb\nc\n", "Qi-<esc>jQq", ""},
		{"macro with a count", "#[a|]#\nb\nc\nd\n", "Qghi-<esc>jghQ2q", "-a\n-b\n-c\n#[d|]#\n"},
		{"macro in a register", "#[a|]#b", "\"xQrzQl\"xq", "z#[z|]#"},
		{"macro in a macro", "#[a|]#bcd", "\"xQdQ\"yQ\"xqQ\"yq", "#[d|]#"},
		{"macro of itself", "#[a|]#bcd", "QdqQq", "#[c|]#d"},
		{"stops at an error", "#[a|]#b", "Q/zz<ret>dQ9q", "#[b|]#"},
		{"count and register", "#[a|]#b\nc\n", "xyj3\"_P2\"\"P", "ab\n#[ab\nab\n|]#c\n"},
		{"register for one command", "#[a|]#bc", "\"_ldhp", "a#[b|]#c"},
		{"repeat after a macro", "#[a|]#bcdef", "QdQq.", "#[d|]#ef"},
		{"repeat in a macro", "#[a|]#bcdef", "dQ.Qq", "#[d|]#ef"},
		{"none recorded", "#[a|]#b", "q", "#[a|]#b"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTest(t, c.in)
			e.view.doc.indent = "\t"
			feed(t, e, c.keys)
			if got := shown(e); c.want != "" && got != c.want {
				t.Errorf("%s gives %q, want %q", c.keys, got, c.want)
			}
		})
	}
}

// A change that leaves the text as it is does not modify the file, and is nothing to undo.
func TestSameText(t *testing.T) {
	for _, c := range [][2]string{{"#[12|]#", "~"}, {"a #[b|]#", "rb"}, {"#[|ÄÖ]#x", "<A-`>"}, {"#[one|]# two", "yR"}, {"#[a\nb\n|]#", ":sort<ret>"}} {
		e := newTest(t, c[0])
		feed(t, e, c[1])
		if got := shown(e); got != c[0] || e.view.doc.Modified() || e.view.doc.history.Len() > 0 {
			t.Errorf("%s on %q gives %q, modified %v, with %d steps to undo", c[1], c[0], got, e.view.doc.Modified(), e.view.doc.history.Len())
		}
	}
	// It is one if only a part of it stays.
	e := newTest(t, "#[1a|]#")
	feed(t, e, "~")
	if !e.view.doc.Modified() {
		t.Error("a change of a part is not noticed")
	}
}

func TestRepeatPaste(t *testing.T) {
	e := newTest(t, "#[a|]#\nb\n")
	feed(t, e, "i")
	e.HandlePaste("x(\n")
	feed(t, e, "<esc>jgh.")
	if got := e.view.doc.text.String(); got != "x(\na\nx(\nb\n" {
		t.Errorf("got %q", got)
	}
}

// A count that was mistyped must not take for ever, nor macros in macros.
func TestMacroEnds(t *testing.T) {
	e := newTest(t, "#[a|]#b")
	feed(t, e, "\"aQlQ\"bQ999999\"aqQ\"cQ999999\"bqQ")
	feed(t, e, "999999\"cq")
	wantError(t, e, "stopped after 200000 keys")

	// What a repeat plays counts too: nine times the two keys of the macro, and nine times the
	// five of the change for each.
	e = newTest(t, "#[a|]#b\n")
	feed(t, e, "ixyz<esc>Q9.Q9q")
	if got, want := maxPlayed-e.repeats.left, 9*(2+9*5); got != want {
		t.Errorf("%d keys were counted, want %d", got, want)
	}

	// Each time there is twice as much.
	e = newTest(t, "#[a|]#bc\n")
	feed(t, e, "Q%ypQ99999q")
	wantError(t, e, "stopped after more than 64 MB")
	if n := e.view.doc.text.Len(); n > 3*maxAdded {
		t.Errorf("there are %d MB", n>>20)
	}
}

// All of the command that ends a macro is left out of it.
func TestMacroEnded(t *testing.T) {
	for _, c := range [][3]string{
		{`"aQ`, `Q`, "d"}, {`"aQ`, `"aQ`, "d"}, {`"aQ`, `"b3Q`, "d"}, {`Q`, `2Q`, "d"}, {`Q`, `Q`, "d"},
	} {
		e := newTest(t, "#[a|]#bcdef")
		feed(t, e, c[0]+"d"+c[1])
		name := '@'
		if len(c[0]) > 1 {
			name = 'a'
		}
		if got := (held{keys: e.repeats.macros[name]}).text(); got != c[2] || e.Recording() != 0 {
			t.Errorf("begun with %s and ended with %s it is %q, want %q", c[0], c[1], got, c[2])
		}
		feed(t, e, `2"`+string(name)+"q")
		if got := shown(e); got != "#[d|]#ef" {
			t.Errorf("begun with %s and ended with %s it gives %q", c[0], c[1], got)
		}
	}
	e := newTest(t, "#[a|]#b")
	feed(t, e, `QQ"aQ"aQ`)
	if n := len(e.repeats.macros['@']) + len(e.repeats.macros['a']); n > 0 {
		t.Errorf("with nothing in it a macro has %d keys", n)
	}
}

// What the next keys of a macro are for is not there, so it stops. The user sees no error, as
// it is how one ends that has a count that is larger than what there is.
func TestMacroStopsWhereNothingIs(t *testing.T) {
	for _, c := range [][3]string{
		{"#[a|]#=1\nb=2\nc\nd\n", "Qghf=djQ9q", "1\n2\nc\nd\n"},
		{"#[a|]#b=1\nab=2\ncd\nd\n", "Qght=djQ9q", "=1\n=2\ncd\nd\n"},
		{"#[f|]#(a)\ng(b)\nh\nk(d)\n", "Qghlmi(cX<esc>jQ9q", "f(X)\ng(X)\nh\nk(d)\n"},
		{"#[(|]#a)\n(b)\nc\n(d)\n", "Qghmd(A!<esc>jQ9q", "a!\nb!\nc\n(d)\n"},
		{"#[(|]#a)\n(b)\nc\n(d)\n", "Qghmr([A!<esc>jQ9q", "[a]!\n[b]!\nc\n(d)\n"},
		{"#[(|]#a)\n(b)\nc\n(d)\n", "Qghmmr]jQ9q", "(a]\n(b]\nc\n(d)\n"},
		{"#[1|]#\n2\nc\n4\n", "Qgh<C-a>A!<esc>jQ9q", "2!\n3!\nc\n4\n"},
		// It is as it should be, though there was nothing to do.
		{"#[a|]#\nb\nc\nd\n", "QzoA!<esc>jQ2q", "a!\nb!\nc!\nd\n"},
		// There is one for the first of the cursors.
		{"#[1|]#\n#(x|)#\n", "Qgh<C-a>A!<esc>Q2q", "4!!!\nx!!!\n"},
	} {
		e := newTest(t, c[0])
		feed(t, e, c[1])
		if got := e.view.doc.text.String(); got != c[2] {
			s, _ := e.Status()
			t.Errorf("%s in %q gives %q, want %q: %s", c[1], c[0], got, c[2], s)
		}
	}
}

// What is played takes as long for the last key as for the first.
func TestPlayedInTime(t *testing.T) {
	for _, c := range []struct{ name, lang, in, keys string }{
		{"empty lines", "go", "package a\n#[f|]#unc f() {}\n", "o<esc>4000."},
		{"a long line", "", strings.Repeat("a", 16<<20) + "#[\n|]#", "ix<esc>1000."},
	} {
		e := newTestIn(t, c.lang, c.in)
		began := time.Now()
		feed(t, e, c.keys)
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("%s: %s takes %v", c.name, c.keys, took)
		}
	}
}

// A key can type a character of several runes, such as a flag or an é in two parts, and r puts in all
// of it.
func TestReplaceWithSeveralRunes(t *testing.T) {
	for _, c := range []struct{ typed, in, want string }{
		{"🇬🇧", "#[ab|]#\ncd", "🇬🇧🇬🇧\n#[🇬🇧|]#d"},
		{"e\u0301", "#[ab|]#\ncd", "e\u0301e\u0301\n#[e\u0301|]#d"},
	} {
		e := newTest(t, c.in)
		feed(t, e, "r")
		e.HandleKey(term.KeyEvent{Key: term.Key{Code: []rune(c.typed)[0]}, Text: c.typed})
		feed(t, e, "jgh.")
		if got := shown(e); got != c.want {
			t.Errorf("%q gives %q, want %q", c.typed, got, c.want)
		}
	}
}

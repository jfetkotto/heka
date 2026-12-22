package editor

import (
	"os"
	"regexp"
	"testing"
)

func TestLastChange(t *testing.T) {
	const text = "#[a|]#a\nbb\ncc\ndd\nee\nff\ngg\nhh\n"
	for _, c := range [][3]string{
		{"4jixy<esc>gg", "g.", "aa\nbb\ncc\ndd\nx#[y|]#ee\nff\ngg\nhh\n"},
		// Again goes on to the one before, and says so when there is none.
		{"ix<esc>6jiy<esc>3ggiz<esc>8gg", "g.", "xaa\nbb\n#[z|]#cc\ndd\nee\nff\ngyg\nhh\n"},
		{"ix<esc>6jiy<esc>3ggiz<esc>8gg", "g.g.", "xaa\nbb\nzcc\ndd\nee\nff\ng#[y|]#g\nhh\n"},
		{"ix<esc>6jiy<esc>3ggiz<esc>8gg", "g.g.g.", "#[x|]#aa\nbb\nzcc\ndd\nee\nff\ngyg\nhh\n"},
		{"ix<esc>6jiy<esc>3ggiz<esc>8gg", "3g.", "#[x|]#aa\nbb\nzcc\ndd\nee\nff\ngyg\nhh\n"},
		{"ix<esc>6jiy<esc>3ggiz<esc>8gg", "9g.g.", "#[x|]#aa\nbb\nzcc\ndd\nee\nff\ngyg\nhh\n"},
		{"ix<esc>6jiy<esc>3ggiz<esc>8gg", "g.g.jg.", "xaa\nbb\n#[z|]#cc\ndd\nee\nff\ngyg\nhh\n"}, // anew from elsewhere
		{"ix<esc>6jiy<esc>", "g.", "#[x|]#aa\nbb\ncc\ndd\nee\nff\ngyg\nhh\n"},                    // it is where the latest is
		{"ix<esc>jiy<esc>jiz<esc>8gg", "g.g.", "xaa\nbyb\ncc#[z|]#\ndd\nee\nff\ngg\nhh\n"},       // next to each other
		{"5jd3ggd8gg", "g.", "aa\nbb\n#[c|]#\ndd\nee\nf\ngg\nhh\n"},
		{"5jxdgg", "g.", "aa\nbb\ncc\ndd\nee\n#[g|]#g\nhh\n"},
		{"ix<esc>6jiy<esc>uggjj", "g.", "#[x|]#aa\nbb\ncc\ndd\nee\nff\ngg\nhh\n"}, // what was undone is gone
		{"ix<esc>6jiy<esc>uUggjj", "g.", "xaa\nbb\ncc\ndd\nee\nff\ng#[y|]#g\nhh\n"},
		{"6jiy<esc>ggOx<esc>5gg", "g.g.", "x\naa\nbb\ncc\ndd\nee\nff\n#[y|]#gg\nhh\n"}, // moved by what came later
		{"6jiy<esc>gg", "g.<C-o>", "#[a|]#a\nbb\ncc\ndd\nee\nff\nygg\nhh\n"},
	} {
		e := newTest(t, text)
		feed(t, e, goLine.ReplaceAllString(c[0]+c[1], "${1}G"))
		if got := shown(e); got != c[2] {
			t.Errorf("%s then %s gives\n%q, want\n%q", c[0], c[1], got, c[2])
		}
	}
	e := newTest(t, text)
	feed(t, e, "g.")
	wantError(t, e, "nothing was changed")
	feed(t, e, "ix<esc>g.")
	wantStatus(t, e, "there is no change before this one")
	feed(t, e, "jjjg.g.")
	wantStatus(t, e, "there is no change before this one")
}

// It goes by the history, which can be from an earlier session or have a change from outside.
func TestLastChangeKept(t *testing.T) {
	dir, file := setup(t, "a\nb\nc\nd\ne\nf\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, "4jix<esc>gg:w<ret>")
	s.close()
	s = start(t, dir, allOn, file)
	feed(t, s.Editor, "ggg.")
	if got := shown(s.Editor); got != "a\nb\nc\nd\n#[x|]#e\nf\n" {
		t.Errorf("in the next session it is %q", got)
	}
	if err := os.WriteFile(file, []byte("a\nb2\nc\nd\nxe\nf\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	feed(t, s.Editor, ":reload<ret>gg4jjg.")
	if l := s.view.doc.text.Line(s.cursor(s.view)); l != 1 {
		t.Errorf("after a change from outside it goes to line %d", l+1)
	}
	s.close()
}

// goLine is a line to go to, as in 8gg.
var goLine = regexp.MustCompile(`([0-9])gg`)

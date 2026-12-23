package diff

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestConflicts(t *testing.T) {
	const two = "<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> feature/x y\n"
	const three = "<<<<<<< HEAD\nours\n||||||| 1a2b3c\nbase\n=======\ntheirs\n>>>>>>> other\n"
	for _, c := range []struct{ name, in, want string }{
		{"none", "a\nb\n", "[]"},
		{"empty", "", "[]"},
		{"two sides", "a\n" + two + "b\n", "[{1 3 3 5 HEAD feature/x y}]"},
		{"with the base", three, "[{0 2 4 6 HEAD other}]"},
		{"several", two + two + three, "[{0 2 2 4 HEAD feature/x y} {5 7 7 9 HEAD feature/x y} {10 12 14 16 HEAD other}]"},
		{"no line end", "<<<<<<< a\n=======\n>>>>>>> b", "[{0 1 1 2 a b}]"},
		{"other line ends", "<<<<<<< a\r\nx\r\n=======\r\n>>>>>>> b\r\n", "[{0 2 2 3 a b}]"},
		{"no names", "<<<<<<<\n=======\n>>>>>>>\n", "[{0 1 1 2  }]"},
		{"a title", "Title\n=======\n\n> a\n>>>>>>> b\n", "[]"},
		{"a title in theirs", "<<<<<<< a\n=======\nTitle\n=======\n>>>>>>> b\n", "[{0 1 1 4 a b}?]"},
		{"not whole", "<<<<<<< a\nx\n=======\ny\n", "[]"},
		{"no middle", "<<<<<<< a\nx\n>>>>>>> b\n", "[]"},
		{"begun again", "<<<<<<< a\nx\n" + two, "[{2 4 4 6 HEAD feature/x y}]"},
		{"longer marks in the base", "<<<<<<< a\n||||||| m\n<<<<<<<<< p\n=========\n>>>>>>>>> q\n=======\n>>>>>>> b\n", "[{0 1 5 6 a b}]"},
		{"no space", "<<<<<<<a\n=======\n>>>>>>>b\n", "[]"},
	} {
		if got := shown(Conflicts(c.in, Unmerged{})); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// shown returns conflicts with the lines of their marks, and a ? if those between the sides
// can be others.
func shown(list []Conflict) string {
	out := []string{}
	for _, c := range list {
		s := fmt.Sprintf("{%d %d %d %d %s %s}", c.Start, c.Base, c.Mid, c.End, c.Ours, c.Theirs)
		if c.Unsure {
			s += "?"
		}
		out = append(out, s)
	}
	return fmt.Sprint(out)
}

// What has the same line as the middle in it can be told from that by what the sides have.
func TestConflictsWithTitles(t *testing.T) {
	const title, underlined = "License\n=======\n", "\nMIT\n"
	conflict := func(ours, base, theirs string) string {
		return "a\n<<<<<<< x\n" + ours + base + "=======\n" + theirs + ">>>>>>> y\n"
	}
	for _, c := range []struct{ name, in, ours, theirs, want, unknown string }{
		{"in ours", conflict(title+underlined, "", "BSD\n"), "a\n" + title + underlined, "a\nBSD\n", "[{1 6 6 8 x y}]", "[{1 3 3 8 x y}?]"},
		{"in theirs", conflict("BSD\n", "", title+underlined), "a\nBSD\n", "a\n" + title + underlined + "z", "[{1 3 3 8 x y}]", "[{1 3 3 8 x y}?]"},
		{"in both", conflict(title+"1\n", "", title+"2\n"), "a\n" + title + "1\n", "a\n" + title + "2\n", "[{1 5 5 9 x y}]", "[{1 3 3 9 x y}?]"},
		{"in ours, with the base", conflict(title+"1\n", "||||||| z\n0\n", "2\n"), "a\n" + title + "1", "a\n2", "[{1 5 7 9 x y}]", "[{1 3 3 9 x y}?]"},
		{"in the base", conflict("1\n", "||||||| z\n"+title, "2\n"), "a\n1\n", "a\n2\n", "[{1 3 6 8 x y}]", "[{1 3 5 8 x y}?]"},
		{"a side with nothing", conflict("", "", title), "a\n", "a\n" + title, "[{1 2 2 5 x y}]", "[{1 2 2 5 x y}?]"},
		{"other line ends", conflict(title, "", "2\n"), "a\r\nLicense\r\n=======\r\n", "a\r\n2\r\n", "[{1 4 4 6 x y}]", "[{1 3 3 6 x y}?]"},
		{"changed since", conflict(title+"1!\n", "", "2\n"), "a\n" + title + "1\n", "a\n2\n", "[{1 3 3 7 x y}?]", "[{1 3 3 7 x y}?]"},
		{"part of a line", conflict("1\n=======\n", "", "2\n"), "a\n11\n=======\n", "a\n2\n", "[{1 3 3 6 x y}?]", "[{1 3 3 6 x y}?]"},
		{"either way", conflict("1\n=======\n1\n", "", "1\n"), "1\n=======\n1\n", "1\n=======\n1\n", "[{1 3 3 7 x y}?]", "[{1 3 3 7 x y}?]"},
		{"nothing but marks", conflict("", "||||||| z\n", "=======\n"), "", "", "[{1 2 3 5 x y}?]", "[{1 2 3 5 x y}?]"},
		{"a bar in theirs", conflict("1\n", "", "||||||| z\n"), "", "", "[{1 3 3 5 x y}]", "[{1 3 3 5 x y}]"},
	} {
		if got := shown(Conflicts(c.in, Unmerged{Ours: c.ours, Theirs: c.theirs})); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
		if got := shown(Conflicts(c.in, Unmerged{})); got != c.unknown {
			t.Errorf("%s with nothing known: %s, want %s", c.name, got, c.unknown)
		}
	}

	// No end of marks is no end of work.
	many := conflict(strings.Repeat("||||||| z\n", 5000), "", strings.Repeat("=======\n", 5000))
	began := time.Now()
	if got := Conflicts(many, Unmerged{Ours: many, Theirs: many}); len(got) != 1 || !got[0].Unsure {
		t.Errorf("there are %d conflicts", len(got))
	}
	if d := time.Since(began); d > 5*time.Second {
		t.Errorf("many marks take %v", d)
	}
}

// Marks can be longer, for a text that is about conflicts.
func TestConflictsWithOtherMarks(t *testing.T) {
	const s = "<<<<<<< x\n1\n=======\n2\n>>>>>>> y\n<<<<<<<<<< x\n1\n=======\n==========\n2\n>>>>>>>>>> y\n<<< x\n===\n>>> y\n"
	for size, want := range map[int]string{0: "[{0 2 2 4 x y}]", 7: "[{0 2 2 4 x y}]", 10: "[{5 8 8 10 x y}]", 3: "[{11 12 12 13 x y}]", 9: "[]", 1 << 40: "[]", -1: "[{0 2 2 4 x y}]"} {
		if got := shown(Conflicts(s, Unmerged{Size: size})); got != want {
			t.Errorf("with %d: %s, want %s", size, got, want)
		}
		if got := Marked(s, Unmerged{Size: size}); got != (want != "[]") {
			t.Errorf("with %d it is marked: %v", size, got)
		}
	}
}

func TestMarked(t *testing.T) {
	for in, want := range map[string]bool{
		"": false, "a\n=======\n": false, "x <<<<<<< a\n": false, "<<<<<<<\n": false,
		"<<<<<<< a\n": true, "x\n>>>>>>> b": true, "<<<<<<<< a\n": false,
	} {
		if got := Marked(in, Unmerged{}); got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
}

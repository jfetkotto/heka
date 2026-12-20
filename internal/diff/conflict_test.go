package diff

import (
	"fmt"
	"testing"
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
		{"a title in theirs", "<<<<<<< a\n=======\nTitle\n=======\n>>>>>>> b\n", "[{0 1 1 4 a b}]"},
		{"not whole", "<<<<<<< a\nx\n=======\ny\n", "[]"},
		{"no middle", "<<<<<<< a\nx\n>>>>>>> b\n", "[]"},
		{"begun again", "<<<<<<< a\nx\n" + two, "[{2 4 4 6 HEAD feature/x y}]"},
		{"longer marks in the base", "<<<<<<< a\n||||||| m\n<<<<<<<<< p\n=========\n>>>>>>>>> q\n=======\n>>>>>>> b\n", "[{0 1 5 6 a b}]"},
		{"no space", "<<<<<<<a\n=======\n>>>>>>>b\n", "[]"},
	} {
		if got := fmt.Sprint(Conflicts(c.in)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestMarked(t *testing.T) {
	for in, want := range map[string]bool{
		"": false, "a\n=======\n": false, "x <<<<<<< a\n": false, "<<<<<<<\n": false,
		"<<<<<<< a\n": true, "x\n>>>>>>> b": true, "<<<<<<<< a\n": false,
	} {
		if got := Marked(in); got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
}

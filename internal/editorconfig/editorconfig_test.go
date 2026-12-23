package editorconfig

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestPatterns(t *testing.T) {
	for _, c := range []struct{ glob, yes, no string }{
		{"*", "a a.c d/a.c .x", ""},
		{"*.c", "a.c d/a.c d/e/a.c .c", "a.cc a.c/b ac"},
		{"/*.c", "a.c", "d/a.c"},
		{"d/*.c", "d/a.c", "a.c e/d/a.c d/e/a.c"},
		{"d/**.c", "d/a.c d/e/a.c", "a.c"},
		{"d/**/a.c", "d/a.c d/e/a.c d/e/f/a.c", "a.c da.c dx/a.c"},
		{"**/a.c", "a.c d/a.c", "xa.c"},
		{"a?.c", "ab.c aé.c", "a.c a/.c"},
		{"[ab].c", "a.c b.c", "c.c ab.c"},
		{"[!ab].c", "c.c", "a.c b.c"},
		{"[a-c].c", "b.c", "d.c"},
		{"x[a/b].c", "x[a/b].c", "xa.c"},
		{"*.{c,h}", "a.c a.h", "a.cpp a.{c,h}"},
		{"{Makefile,*.mk}", "Makefile d/a.mk", "Makefile2"},
		{"*.{c,{h,x}pp}", "a.c a.hpp a.xpp", "a.pp"},
		{"{a}.c", "{a}.c", "a.c"},
		{"{a,b.c", "{a,b.c", "a b.c"},
		{"a}.c", "a}.c", "a.c"},
		{"f{1..12}", "f1 f7 f12", "f0 f13 f f1x"},
		{"f{-2..2}", "f-2 f0 f2", "f-3 f3"},
		{"f{3..1}", "f2", "f4"},
		{"{a,f{1..3}}", "a f2", "f4 f"},
		{"f{1..3}*", "f1 f12 f3x", "f0 f4 f"},
		{"{1..3}{1..3}", "11 23", "1 14 41 111"},
		{"f{8..12}{,x}", "f8 f9x f08 f+12", "f7 f13 f1 f-8"},
		{"f{-9223372036854775808..9223372036854775807}", "f0 f-9223372036854775808", "f9223372036854775808 f-9223372036854775809"},
		{`\*.c`, "*.c", "a.c"},
		{`a\{b,c\}`, "a{b,c}", "ab"},
		{"é*", "éa", "ea"},
		{"a.c", "a.c d/a.c", "abc"},
	} {
		p, err := compile(c.glob)
		if err != nil {
			t.Errorf("%s: %v", c.glob, err)
			continue
		}
		s := section{pattern: p}
		for _, path := range strings.Fields(c.yes) {
			if !s.matches(path) {
				t.Errorf("%s is not for %s", c.glob, path)
			}
		}
		for _, path := range strings.Fields(c.no) {
			if s.matches(path) {
				t.Errorf("%s is for %s", c.glob, path)
			}
		}
	}
	if _, err := compile("{1..99999999999999999999}"); err == nil {
		t.Error("the number is too large")
	}
}

// What is found of all braces at once is what looking at each by itself gives.
func TestChoices(t *testing.T) {
	alone := func(s string) (choice, closed bool) {
		depth := 0
		for i := 0; i < len(s); i++ {
			switch s[i] {
			case '\\':
				i++
			case '{':
				depth++
			case ',':
				choice = choice || depth == 1
			case '}':
				if depth--; depth == 0 {
					return choice, true
				}
			}
		}
		return false, false
	}
	r := rand.New(rand.NewPCG(1, 2))
	for range 20_000 {
		var s strings.Builder
		for range r.IntN(16) {
			s.WriteByte(`{{{}}},,\ab`[r.IntN(11)])
		}
		glob := s.String()
		found := choicesIn(glob)
		for i := 0; i < len(glob); i++ {
			if glob[i] == '\\' {
				i++
				continue
			}
			if glob[i] != '{' {
				continue
			}
			want, end := alone(glob[i:])
			if got, ok := found[i]; got != want || ok != end {
				t.Fatalf("the brace at %d of %s is a choice: %v, closed: %v, want %v and %v", i, glob, got, ok, want, end)
			}
		}
	}
}

func TestBetween(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		size := []int{3, 20, 300, 20000}[r.IntN(4)]
		a, b := r.IntN(2*size)-size, r.IntN(2*size)-size
		a, b = min(a, b), max(a, b)
		re := regexp.MustCompile("^" + between(a, b) + "$")
		for _, n := range []int{a - 1, a, a + 1, b - 1, b, b + 1, 0, -a, -b, 10 * a, a / 10, r.IntN(2*size) - size} {
			if got, want := re.MatchString(strconv.Itoa(n)), a <= n && n <= b; got != want {
				t.Fatalf("%d from %d to %d: %v, by %s", n, a, b, got, re)
			}
		}
	}
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFor(t *testing.T) {
	top := t.TempDir()
	write(t, filepath.Join(top, Name), "[*]\nindent_size = 7\n")
	write(t, filepath.Join(top, "p", Name), "\ufeff# all\nRoot = TRUE\r\n\r\n[*]\nIndent_Style = Space\nmax_line_length = 100\nindent_size=2 ; two\ntrim_trailing_whitespace = true\nother = 1\n\n[Makefile]\nindent_style = tab\nindent_size = unset\ntab_width = 8\nmax_line_length = off\n[*.txt]\ninsert_final_newline = false\nend_of_line = crlf\ncharset = latin1\n")
	write(t, filepath.Join(top, "p", "sub", Name), "[*.c]\nindent_size = tab\ntab_width = 3\n")
	yes, no := true, false
	for path, want := range map[string]Config{
		"p/a.c":        {Style: "space", Size: 2, TabWidth: 2, MaxLine: 100, Trim: &yes},
		"p/Makefile":   {Style: "tab", TabWidth: 8, Trim: &yes},
		"p/a.txt":      {Style: "space", Size: 2, TabWidth: 2, MaxLine: 100, Trim: &yes, FinalLine: &no, EndOfLine: "\r\n", Charset: "latin1"},
		"p/sub/a.c":    {Style: "space", Size: 3, TabWidth: 3, MaxLine: 100, Trim: &yes},
		"p/no/such.go": {Style: "space", Size: 2, TabWidth: 2, MaxLine: 100, Trim: &yes},
		"a.c":          {Size: 7, TabWidth: 7},
	} {
		got, err := For(filepath.Join(top, path))
		if err != nil {
			t.Errorf("%s: %v", path, err)
		}
		same := func(a, b *bool) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
		if !same(got.Trim, want.Trim) || !same(got.FinalLine, want.FinalLine) {
			t.Errorf("%s has the wrong ends", path)
		}
		got.Trim, got.FinalLine, want.Trim, want.FinalLine = nil, nil, nil, nil
		if got != want {
			t.Errorf("%s has %+v, want %+v", path, got, want)
		}
	}
}

// What makes no sense is told with its line, and the rest counts.
func TestMistakes(t *testing.T) {
	for in, want := range map[string]string{
		"root = true\n[*\nindent_size = 3\n[*]\nindent_style = tab\n":                                   ":2: a section is",
		"root = true\nwhat\n[*]\nindent_style = tab\n":                                                  ":2: this is neither",
		"root = true\n[*]\nindent_style = tab\nindent_size = many\n":                                    ":4: indent_size is a number",
		"root = true\n[*]\nindent_style = tab\ntab_width = 0\n":                                         ":4: tab_width is a number",
		"root = true\n[*]\nindent_style = tab\nend_of_line = cr\n":                                      ":4: end_of_line is lf or crlf",
		"root = true\n[*]\nindent_style = tab\nmax_line_length = long\n":                                ":4: max_line_length is a number from 1, or off",
		"root = true\n[*]\nindent_style = tab\ncharset = klingon\n":                                     ":4: charset is",
		"root = true\n[*]\nindent_style = tab\ntrim_trailing_whitespace = perhaps\n":                    ":4: trim_trailing_whitespace is true or false",
		"root = true\n[*" + strings.Repeat("{", 4096) + "]\nindent_size = 3\n[*]\nindent_style = tab\n": ":2: a pattern has no more than 4096 bytes",
	} {
		path := filepath.Join(t.TempDir(), Name)
		write(t, path, in)
		c, err := For(filepath.Join(filepath.Dir(path), "a.c"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.80q has the error %v, want one with %q", in, err, want)
		}
		if c.Style != "tab" || c.Size != 0 {
			t.Errorf("%.80q has %+v", in, c)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add("[*.{c,h}]\nindent_size=2\n", "a.c")
	f.Add("[{1..3}[!a]\\", "2b")
	f.Fuzz(func(t *testing.T, s, path string) {
		c, _ := parse(s, "x")
		for _, s := range c.sections {
			s.matches(path)
		}
	})
}

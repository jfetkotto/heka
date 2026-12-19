package lsp

import "testing"

func TestGlob(t *testing.T) {
	for _, c := range []struct {
		glob, yes, no string
	}{
		{"*.go", "a.go", "b/a.go"}, {"**/*.go", "a.go", "a.god"}, {"**/*.go", "x/y/a.go", "x/y/a.c"}, {"a/**", "a/b/c", "b/a"},
		{"*.{a,b?}", "x.bc", "x.b"}, {"[!a-c]x", "dx", "ax"}, {"[a-c]x", "bx", "dx"}, {"é.+(x)", "é.+(x)", "é..(x)"}, {"a,b", "a,b", "a"}, {"{*.x,**/{y,z}}", "q/z", "q/x"},
	} {
		re, err := compileGlob(c.glob, false)
		if err != nil || !re.MatchString(c.yes) || re.MatchString(c.no) {
			t.Errorf("%s: %v %v", c.glob, re, err)
		}
	}
	if _, err := compileGlob("{a", false); err == nil {
		t.Error("an open { is fine")
	}
}

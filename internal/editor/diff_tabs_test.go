package editor

import (
	"slices"
	"testing"
)

// Differences have tabs as wide as in the files, whether those are open or not.
func TestDiffTabWidth(t *testing.T) {
	repository(t, ".editorconfig=root=true\n[*.go]\ntab_width=8\n[*.c]\ntab_width=2\n", "a.go=\ta\n", "b.c=\ta\n", "c.txt=\ta\n")
	for _, name := range []string{"a.go", "b.c", "c.txt"} {
		writeTestFile(t, name, "\tb\n", 0o644)
	}
	e := newTest(t, "#[|]#")
	e.options.Git, e.options.EditorConfig = true, true
	e.Resize(120, 40)
	feed(t, e, ":open a.go<ret>")
	compared(t, e)
	widths := func(keys string) (out []int) {
		t.Helper()
		feed(t, e, keys)
		loaded(t, e)
		for range 3 {
			out = append(out, e.picker.DiffTabWidth())
			feed(t, e, "<down>")
		}
		feed(t, e, "<esc>")
		return out
	}
	if got := widths("<space>gg"); !slices.Equal(got, []int{8, 2, 4}) {
		t.Errorf("changes have tabs of %v", got)
	}
	if got := widths(":replace ^.b$ c<ret>"); !slices.Equal(got, []int{8, 2, 4}) {
		t.Errorf("replacing has tabs of %v", got)
	}
	feed(t, e, "ix<esc><space>u")
	if got := e.picker.DiffTabWidth(); got != 8 {
		t.Errorf("the undo tree has tabs of %d", got)
	}
}

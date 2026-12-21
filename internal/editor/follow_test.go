package editor

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPickLinkedFiles(t *testing.T) {
	out := t.TempDir()
	writeTestFile(t, filepath.Join(out, "c"), "find me\n", 0o644)
	project(t, "a=x\n")
	if err := os.Symlink(out, "ip"); err != nil {
		t.Fatal(err)
	}
	for _, links := range []bool{false, true} {
		e := openTest(t, filepath.Join(out, "c"))
		e.Resize(100, 20)
		e.options.FollowSymlinks = links
		feed(t, e, " f")
		until(t, e, "listed", func() bool { return !e.picker.loading })
		if got := slices.Contains(e.picker.items, "ip/c"); got != links {
			t.Errorf("with links %v the list has %q", links, e.picker.items)
		}
		feed(t, e, "<esc> /find me")
		until(t, e, "searched", func() bool { return !e.picker.loading })
		if got := len(e.picker.items) == 1; got != links {
			t.Errorf("with links %v it finds %q", links, e.picker.items)
		}
		if links {
			feed(t, e, "<ret>")
			if len(e.docs) != 1 {
				t.Error("the file is open twice, by both of its names")
			}
		}
	}
}

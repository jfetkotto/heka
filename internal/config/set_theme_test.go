package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetTheme(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"value", "theme = \"nord\"\n", "theme = \"rose_pine\"\n"},
		{"comments stay", "# mine\ntheme = 'nord' # dark\n", "# mine\ntheme = \"rose_pine\" # dark\n"},
		{"not the one in a comment", "# theme = \"a\"\ntheme = \"nord\"\n", "# theme = \"a\"\ntheme = \"rose_pine\"\n"},
		{"none yet", "[editor]\nauto-pairs = false\n", "theme = \"rose_pine\"\n[editor]\nauto-pairs = false\n"},
		{"empty file", "", "theme = \"rose_pine\"\n"},
		// These are errors, and leave the file as it is.
		{"broken", "theme = \n", ""},
		{"quoted key", "\"theme\" = \"nord\"\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.toml")
			if err := os.WriteFile(path, []byte(c.in), 0o644); err != nil {
				t.Fatal(err)
			}
			err := SetTheme(dir, "rose_pine")
			want := c.want
			if want == "" {
				want = c.in
			}
			if failed := c.want == ""; failed != (err != nil) {
				t.Errorf("error is %v", err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestSetThemeWithoutFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "heka")
	if err := SetTheme(dir, "nord"); err != nil {
		t.Fatal(err)
	}
	c, err := Load(dir)
	if err != nil || c.Theme != "nord" {
		t.Errorf("theme is %q, %v", c.Theme, err)
	}
}

// A config.toml is often a link to one in a repository of settings.
func TestSetThemeKeepsLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "heka.toml")
	if err := os.WriteFile(target, []byte("theme = \"nord\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.toml")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if err := SetTheme(dir, "rose_pine"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("it is no longer a link: %v", err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "theme = \"rose_pine\"\n" {
		t.Errorf("what it links to is %q, %v", got, err)
	}
}

package config

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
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

// What cannot be replaced by a new file, as it has another name too, is written over. If there is
// no room for that, all is as it was.
func TestSettingsOnFullDisk(t *testing.T) {
	for _, names := range []int{1, 2} {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.toml")
		mine := "[editor]\nauto-pairs = false\n" + strings.Repeat("# what I found out about these settings\n", 200) + "[editor.rulers]\nshow = true\n"
		if err := os.WriteFile(path, []byte(mine), 0o644); err != nil {
			t.Fatal(err)
		}
		if names > 1 {
			if err := os.Link(path, filepath.Join(dir, "in-my-dotfiles.toml")); err != nil {
				t.Skip(err)
			}
		}
		var limit syscall.Rlimit
		if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
			t.Skip(err)
		}
		little := limit
		little.Cur = 8 << 10
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &little); err != nil {
			t.Skip(err)
		}
		_, err := Update(dir, "config.toml")
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
			t.Fatal(err)
		}
		if err == nil {
			t.Fatal("there is no error")
		}
		if now, _ := os.ReadFile(path); string(now) != mine {
			t.Errorf("with %d names the error is %v, and of %d bytes %d are left", names, err, len(mine), len(now))
		}
		if in, err := os.ReadDir(dir); err != nil || len(in) != names {
			t.Errorf("there are %v, %v", in, err)
		}
	}
}

// The settings are in a new file before they take the place of the old one, so that there is
// never only a part of them.
func TestSettingsAreReplaced(t *testing.T) {
	for name, change := range map[string]func(dir string) error{
		"theme":  func(dir string) error { return SetTheme(dir, "nord") },
		"update": func(dir string) error { _, err := Update(dir, "config.toml"); return err },
	} {
		t.Run(name, func(t *testing.T) {
			real, dir := t.TempDir(), t.TempDir()
			file, link := filepath.Join(real, "settings"), filepath.Join(dir, "config.toml")
			if err := os.WriteFile(file, []byte("[editor]\nauto-pairs = false\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(file, link); err != nil {
				t.Fatal(err)
			}
			was, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := change(dir); err != nil {
				t.Fatal(err)
			}
			now, err := os.Lstat(file)
			if err != nil {
				t.Fatal(err)
			}
			if os.SameFile(was, now) || now.Mode() != was.Mode() || now.Size() <= was.Size() {
				t.Errorf("it was %v and is %v", was, now)
			}
			if to, err := os.Readlink(link); err != nil || to != file {
				t.Errorf("the link leads to %q, %v", to, err)
			}
			if in, err := os.ReadDir(real); err != nil || len(in) != 1 {
				t.Errorf("there are %v, %v", in, err)
			}

			if err := os.Chmod(file, 0o400); err != nil {
				t.Fatal(err)
			}
			if err := SetTheme(dir, "gruvbox"); err == nil {
				t.Error("a file that is read-only is replaced")
			}
		})
	}
}

package tutorial

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWrite(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	config := "[commit]\n\tgpgsign = true\n[user]\n\tname = Somebody\n[gpg]\n\tprogram = false\n[core]\n\thooksPath = " + home +
		"\n\texcludesFile = ~/ignored\n\tattributesFile = ~/attributes\n[filter \"no\"]\n\tclean = false\n\trequired = true\n"
	for name, s := range map[string]string{".gitconfig": config, "pre-commit": "#!/bin/sh\nexit 1\n", "ignored": "*.txt\n*.md\n", "attributes": "*.go filter=no\n"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(home, "state", "tutorial")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	read := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		return string(b)
	}
	path, err := Write(dir, false)
	if err != nil || path != filepath.Join(dir, "tutorial.md") || read("tutorial.md") != Text() {
		t.Fatalf("it is in %s, %v", path, err)
	}
	if got := git("log", "--format=%an: %s %D") + git("status", "-s"); got != "You: Begin the tutorial HEAD -> main\n" {
		t.Errorf("git has %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".gitconfig")); string(b) != config {
		t.Errorf("the settings of the user are now\n%s", b)
	}

	put := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("tutorial.md", "mine\n")
	put("other", "mine\n")
	git("commit", "-qam", "Mine")
	if err := os.Remove(filepath.Join(dir, "shopping.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(dir, false); err != nil || read("tutorial.md") != "mine\n" || read("shopping.txt") == "" {
		t.Errorf("going on changes it to %q, %v", read("tutorial.md"), err)
	}
	if _, err := Write(dir, true); err != nil || read("tutorial.md") != Text() || read("other") != "mine\n" || strings.Count(git("log", "--oneline"), "\n") != 1 {
		t.Errorf("starting again gives %q, %v", read("tutorial.md"), err)
	}

	// A Mac without its tools has one that does nothing.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\necho 'xcrun: error: invalid active developer path' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"none": "", "stub": bin} {
		t.Setenv("PATH", path)
		dir = filepath.Join(home, name)
		if _, err := Write(dir, false); err != nil || read("shapes.go") == "" {
			t.Errorf("without git there is %v", err)
		}
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			t.Error("there is a repository")
		}
	}
}

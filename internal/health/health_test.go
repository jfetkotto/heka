package health

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/lsp/lsptest"
)

// place sets up a home with files of settings, and programs to find.
func place(t *testing.T, files map[string]string, programs ...string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "cfg"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("PATH", filepath.Join(dir, "bin"))
	put := func(path, s string, mode os.FileMode) {
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(s), mode); err != nil {
			t.Fatal(err)
		}
	}
	for name, s := range files {
		put("cfg/heka/"+name, s, 0o644)
	}
	for _, name := range programs {
		put("bin/"+name, "#!/bin/sh\necho "+name+" version 1.2\n", 0o755)
	}
}

func reported(t *testing.T, about, fails string, want ...string) {
	t.Helper()
	var sb strings.Builder
	err := Report(&sb, about)
	if fails == "" && err != nil || fails != "" && (err == nil || !strings.Contains(err.Error(), fails)) {
		t.Errorf("the error is %v, want %q", err, fails)
	}
	for _, s := range want {
		if !strings.Contains(sb.String(), s) {
			t.Errorf("there is no %q in\n%s", s, sb.String())
		}
	}
}

func TestMain(m *testing.M) {
	lsptest.Main()
	os.Exit(m.Run())
}

func TestReport(t *testing.T) {
	place(t, nil, "git", "gopls")
	reported(t, "", "", "config.toml    not there", "✓ git            1.2", "! ripgrep        not found", "✓ gopls          for go: ~/bin/gopls",
		"others that heka knows are not installed", "✓ state          ~/state/heka")
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "cfg")); err == nil {
		t.Error("it made the settings")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "state")); err == nil {
		t.Error("it made the state")
	}

	place(t, map[string]string{"languages.toml": "[server.zls]\nenable = true\n"}, "clangd")
	reported(t, "", "", "✓ clangd", "! zls", "others that heka knows are not installed")

	place(t, map[string]string{"config.toml": "theme = \"nord\"\n", "languages.toml": "[server.gopls]\nenable = false\n[language.go]\nformatter = [\"gofumpt\"]\n"})
	reported(t, "", "", "✓ theme          nord", "heka setup update", "gopls          turned off", "! go             formats go: gofumpt is not installed")
	if s, _ := os.ReadFile(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "heka/config.toml")); string(s) != "theme = \"nord\"\n" {
		t.Errorf("it changed the settings to %q", s)
	}

	place(t, map[string]string{"config.toml": "thame = \"nord\"\n", "languages.toml": "x = [\n"})
	reported(t, "", "2 things", "✗ config.toml", "line 1: there is no setting thame", "✗ languages.toml")
	place(t, map[string]string{"config.toml": "theme = \"none such\"\n"})
	reported(t, "", "one thing", "✗ theme")
	place(t, map[string]string{"config.toml": "[editor.split-lines]\ncolour = \"#5f87af\"\n"})
	reported(t, "", "one thing", "✗ theme", "the theme has no colour")
	place(t, map[string]string{"config.toml": "[editor.git.aliases]\nw = \"push\"\n"})
	reported(t, "", "one thing", "✗ aliases")
	place(t, map[string]string{"config.toml": "[editor.git]\ntrusted-repositories = [\"work/mine\"]\n"})
	reported(t, "", "one thing", "✗ git            trusted-repositories: \"work/mine\" does not begin with")
	place(t, map[string]string{"config.toml": "theme = \"\"\n"}) // which heka asks about at the start
	reported(t, "", "one thing", "✗ theme          none is set")
}

// What it says of files with settings is what heka setup does about them.
func TestReportFiles(t *testing.T) {
	place(t, map[string]string{"config.toml": "[editor]\nrulers = { show = true }\n", "languages.toml": ""})
	reported(t, "", "", "to be added by hand, as their table is not written as [table]: editor.rulers.")
	dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "heka")
	for _, file := range config.Files {
		if _, err := config.Update(dir, file); err != nil {
			t.Fatal(err)
		}
	}
	var sb strings.Builder
	if err := Report(&sb, ""); err != nil {
		t.Error(err)
	}
	if s := sb.String(); strings.Contains(s, "heka setup") || !strings.Contains(s, "to be added by hand") {
		t.Errorf("after heka setup update it says\n%s", s)
	}

	place(t, map[string]string{"languages.toml": ""})
	path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "heka/config.toml")
	if err := os.Symlink("gone.toml", path); err != nil {
		t.Fatal(err)
	}
	reported(t, "", "one thing", "✗ config.toml    ", "is a link to gone.toml, which is not there")
}

// A program that is asked for its version can leave another behind that keeps its output open.
func TestReportGoesOn(t *testing.T) {
	place(t, nil, "rg")
	rg := filepath.Join(os.Getenv("HOME"), "bin/rg")
	if err := os.WriteFile(rg, []byte("#!/bin/sh\n/bin/sleep 20 &\necho ripgrep 1.2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	reported(t, "", "", "✓ ripgrep        1.2")
	if d := time.Since(began); d > 15*time.Second {
		t.Errorf("the report takes %v", d)
	}
}

func TestReportLanguage(t *testing.T) {
	place(t, nil, "gopls")
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("p/q", 0o755); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]string{"p/go.mod": "module x\n", "p/q/script": "#!/bin/bash\n"} {
		if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reported(t, "p/q/x.go", "one thing", "go\n", "✓ colours", "✓ folding", "✓ gopls", "it ends before it answers", "it is formatted")
	reported(t, "golang", "one thing", "go\n")
	reported(t, "p/q/script", "", "bash\n", "bash-language-server is not installed")
	reported(t, "git-commit", "", "none is set")

	// Some files have a language by the directory that they are in.
	if err := os.Mkdir("conf.d", 0o755); err != nil {
		t.Fatal(err)
	}
	reported(t, "conf.d/default.conf", "", "nginx\n")
	t.Chdir("conf.d")
	reported(t, "default.conf", "", "nginx\n")
	if err := syscall.Mkfifo("pipe", 0o600); err != nil {
		t.Fatal(err)
	}
	reported(t, "pipe", "there is no language pipe") // and nothing to wait for
	t.Chdir(dir)

	place(t, map[string]string{"languages.toml": "[server.gopls]\ncommand = ['" + strings.Join(lsptest.Command(), "', '") + "']\n"})
	reported(t, "p/q/x.go", "", "it answers after", "/p\n")
	reported(t, "sv", "", "systemverilog\n", "sigils is not installed")
	reported(t, "nonsense", "there is no language nonsense")
}

func TestGitTools(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("there is no git")
	}
	place(t, nil)
	home := os.Getenv("HOME")
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(git, filepath.Join(home, "bin/git")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	reported(t, "", "", "git difftool does not start heka", "git mergetool does not start heka")
	var sb strings.Builder
	if err := Report(&sb, ""); err != nil {
		t.Fatal(err)
	}
	// What it says to add is what git understands, and heka then finds.
	var add []string
	for _, l := range strings.Split(sb.String(), "\n") {
		l, ok := strings.CutPrefix(l, strings.Repeat(" ", 19))
		if ok && (strings.HasPrefix(l, "[") || strings.HasPrefix(l, "    ")) {
			add = append(add, l)
		}
	}
	if err := os.WriteFile("gitconfig", []byte(strings.Join(add, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reported(t, "", "", "✓ difftool       git difftool starts heka", "✓ mergetool      git mergetool starts heka")
	if err := os.WriteFile("gitconfig", []byte("[merge]\ntool = meld\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reported(t, "", "", "git mergetool starts meld")

	// What a repository has in its config is not to do anything to the terminal.
	if out, err := exec.Command(git, "init", "-q", "repo").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if out, err := exec.Command(git, "-C", "repo", "config", "diff.tool", "\x1b]0;title\a").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Chdir("repo")
	reported(t, "", "", "git difftool starts \ufffd]0;title\ufffd.")
}

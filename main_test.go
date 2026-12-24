package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode"

	"github.com/jfetkotto/heka/internal/state"
)

// TestMain has the program of the tests be heka where one of them runs it.
func TestMain(m *testing.M) {
	if os.Getenv("RUN_AS_HEKA") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestCommand(t *testing.T) {
	for args, want := range map[string]string{
		"":                   "",
		"main.go":            "",
		"main.go setup":      "",
		"./setup":            "",
		"-- -x":              "",
		"setup":              "",
		"setup update":       "",
		"version":            "",
		"diff":               "",
		"merge":              "",
		"merge b o t f":      "",
		"merge a":            "heka merge takes nothing, or what git mergetool has: BASE OURS THEIRS FILE",
		"diff a b":           "",
		"tutorial":           "",
		"tutorial restart":   "",
		"tutorial again":     "there is no tutorial again",
		"xxd a b":            "",
		"xxd -g 4 -e a":      "",
		"xxd":                "which file is to be shown in hex?",
		"xxd -g 3 a":         "a group has 1, 2, 4 or 8 bytes, and not 3",
		"xxd -b a":           "there is no option -b",
		"session":            "",
		"session foo":        "",
		"session list":       "",
		"session add foo":    "heka session takes one name, or list: in heka, :session add and :session rm make and remove them",
		"./session":          "",
		"health":             "",
		"health go":          "",
		"health go c":        "there is no health go c",
		"help":               "",
		"--help":             "",
		"setup --update":     "there is no setup --update",
		"setup upgrade":      "there is no setup upgrade",
		"setup update again": "there is no setup update again",
		"version main.go":    "there is no version main.go",
		"-x":                 "there is no -x",
	} {
		run, err := command(strings.Fields(args))
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != want || (run == nil) != (want != "") {
			t.Errorf("heka %s gives error %q, want %q", args, got, want)
		}
	}
}

// Text that is piped into heka is not typed by anybody, so nothing of it is run. What is
// typed in the terminal is.
func TestPiped(t *testing.T) {
	quit := func(keys io.Writer) { _, _ = io.WriteString(keys, ":w! typed\r:q!\r") }
	for _, c := range []struct{ command, wrote, said string }{
		{`printf ':w! piped\r:q!\r' | "$HEKA" a.txt`, "typed", ""},
		{`"$HEKA" a.txt < /dev/null`, "typed", ""},
		{`"$HEKA" a.txt`, "typed", ""},
		{`echo text | "$HEKA"`, "", "heka: text from a pipe cannot be shown"},
		{`"$HEKA" a.txt | cat`, "", "heka: there is no terminal to draw on"},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		said := inTerminal(t, dir, c.command, "NORMAL", quit)
		var wrote []string
		for _, name := range []string{"piped", "typed"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				wrote = append(wrote, name)
			}
		}
		if got := strings.Join(wrote, " "); got != c.wrote || !strings.Contains(said, c.said) {
			t.Errorf("%s wrote %q, want %q, and said %q", c.command, got, c.wrote, said)
		}
	}
}

// The names of files and directories can have in them what does something to a terminal, such as to
// set its title. What heka says of them there only shows.
func TestHarmless(t *testing.T) {
	const evil = "x\x1b]0;title\a\u009b2J"
	dir := filepath.Join(t.TempDir(), evil)
	store := state.Open(filepath.Join(dir, "heka"))
	store.SaveSession(&state.Session{Name: "work", Root: dir, Dir: dir, Time: time.Now(), Files: []state.Spot{{Path: dir + "/a"}}}, false)
	store.Close()
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"session", "list"}, "work "},
		{[]string{"setup"}, "wrote "},
		{[]string{"setup"}, "exists already"},
		{[]string{"setup", "update"}, "has every setting"},
		{[]string{"health"}, "Settings"},
		{[]string{"health", evil}, "there is no language"},
		{[]string{"version", evil}, "usage: "},
	} {
		cmd := exec.Command(os.Args[0], c.args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "RUN_AS_HEKA=1", "HOME="+t.TempDir(), "XDG_CONFIG_HOME="+dir, "XDG_STATE_HOME="+dir)
		out, _ := cmd.CombinedOutput() // some of them fail
		if !strings.Contains(string(out), c.says) || !strings.Contains(string(out), "x\ufffd]0;title\ufffd\ufffd2J") {
			t.Errorf("%q says %q", c.args, out)
		}
		if i := strings.IndexFunc(string(out), func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }); i >= 0 {
			t.Errorf("%q writes %q", c.args, out[i:min(i+20, len(out))])
		}
	}
}

// What differs in a repository that the settings trust is found before the editor runs.
func TestDiffTrusted(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("there is no git")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := func(in, name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Dir = filepath.Join(dir, in)
		cmd.Env = append(os.Environ(), "RUN_AS_HEKA=1", "HOME="+dir, "XDG_CONFIG_HOME="+dir+"/config", "XDG_STATE_HOME="+dir+"/state",
			"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Ann", "GIT_AUTHOR_EMAIL=ann@example.com",
			"GIT_COMMITTER_NAME=Ann", "GIT_COMMITTER_EMAIL=ann@example.com")
		out, err := cmd.CombinedOutput()
		if name == "git" && err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	put := func(name, s string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("sub/a", "one\n")
	put("top/b", "one\n")
	run("sub", "git", "init", "-q")
	run("sub", "git", "add", ".")
	run("sub", "git", "commit", "-qm", "first")
	run("top", "git", "init", "-q")
	run("top", "git", "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", "../sub", "sub")
	run("top", "git", "add", ".")
	run("top", "git", "commit", "-qm", "first")
	put("top/sub/a", "two\n")
	for settings, want := range map[string]string{
		`trusted-repositories = ["` + dir + `"]`: "heka: there is no terminal to draw on", // or it would show it
		`trusted-repositories = 1`:               "config.toml:2:",
	} {
		put("config/heka/config.toml", "[editor.git]\n"+settings+"\n")
		if got := run("top", os.Args[0], "diff", "HEAD"); !strings.Contains(got, want) {
			t.Errorf("with %s it says %q, want %q", settings, got, want)
		}
	}
}

// What a terminal says of itself after heka has ended would be taken for typed by the shell. Over
// a slow connection that is soon the case for a heka that finds nothing to open.
func TestLateAnswers(t *testing.T) {
	const command = `"$HEKA" .; stty raw -echo min 0 time 10; echo "left <$(dd bs=80 count=1 2>/dev/null | tr -d '\033\007\r')>"`
	said := inTerminal(t, t.TempDir(), command, "i=4152000", func(keys io.Writer) {
		time.Sleep(100 * time.Millisecond)
		_, _ = io.WriteString(keys, "\x1b[?2027;2$y\x1b]11;rgb:1e1e/1e1e/2e2e\x07\x1b_Gi=4152000;OK\x1b\\\x1b[?62;4c")
	})
	if !strings.Contains(said, "is not a regular file") || !strings.Contains(said, "left <>") {
		t.Errorf("it ends with %q", said[strings.LastIndex(said, "heka:"):])
	}
}

// Something else can end heka as ctrl-c ends other programs. The terminal is then as it was before.
func TestInterrupted(t *testing.T) {
	dir := t.TempDir()
	const command = `sh -c 'echo $$ > pid; exec "$HEKA" a.txt'; stty -a | tr ' ;' '\n\n' | grep icanon`
	said := inTerminal(t, dir, command, "NORMAL", func(io.Writer) {
		data, err := os.ReadFile(filepath.Join(dir, "pid"))
		if err != nil {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Kill(pid, syscall.SIGINT); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(said, "heka: ended by a signal (interrupt)") || !strings.HasSuffix(strings.TrimSpace(said), "\nicanon") {
		t.Errorf("it ends with %q", said[max(len(said)-200, 0):])
	}
}

// inTerminal runs a command of the shell in a terminal, does something once it shows a
// text, such as to type, and returns all that it wrote. $HEKA is heka.
func inTerminal(t *testing.T, dir, command, shows string, then func(keys io.Writer)) string {
	t.Helper()
	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("there is no script, which gives a program a terminal")
	}
	command = "stty rows 24 cols 80; " + command
	args := []string{"-q", "/dev/null", "/bin/sh", "-c", command}
	if runtime.GOOS == "linux" {
		args = []string{"-q", "-c", command, "/dev/null"}
	}
	cmd := exec.CommandContext(t.Context(), script, args...)
	cmd.Dir = dir
	cmd.Env = slices.Concat(os.Environ(), []string{"RUN_AS_HEKA=1", "HEKA=" + os.Args[0], "SHELL=/bin/sh", "TERM=xterm-256color",
		"HOME=" + dir, "XDG_CONFIG_HOME=" + dir + "/config", "XDG_STATE_HOME=" + dir + "/state"})
	keys, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	screen := &shown{text: shows, seen: make(chan struct{})}
	cmd.Stdout, cmd.Stderr, cmd.WaitDelay = screen, screen, time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case <-ended:
		return screen.String()
	case <-screen.seen:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("%s does not show %q but %q", command, shows, screen)
	}
	then(keys)
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("%s does not end, whatever is typed: %q", command, screen)
	}
	return screen.String()
}

// shown is what a program writes. seen is closed once a text is in it.
type shown struct {
	mu   sync.Mutex
	b    bytes.Buffer
	text string
	seen chan struct{}
}

func (s *shown) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before := strings.Contains(s.b.String(), s.text)
	s.b.Write(p)
	if !before && strings.Contains(s.b.String(), s.text) {
		close(s.seen)
	}
	return len(p), nil
}

func (s *shown) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// Those whose work is in heka ask for their licences to go with it. MODULES.txt has those of the
// modules, and after a change of go.mod this writes it anew:
//
//	WRITE_LICENCES=1 go test -run TestLicences .
//
// On a full disk heka setup says so, and leaves no part of a file for the next one to keep.
func TestSetupOnFullDisk(t *testing.T) {
	dir := t.TempDir()
	run := func(command string) (string, error) {
		cmd := exec.Command("sh", "-c", command, os.Args[0])
		cmd.Env = append(os.Environ(), "RUN_AS_HEKA=1", "HOME="+dir, "XDG_CONFIG_HOME="+dir)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	settings := filepath.Join(dir, "heka", "config.toml")
	out, err := run(`ulimit -f 8 && exec "$0" setup`) // one of the two is larger
	if err == nil || !strings.Contains(out, "file too large") || !strings.Contains(out, "wrote "+filepath.Join(dir, "heka", "languages.toml")) {
		t.Errorf("it ends with %v and\n%s", err, out)
	}
	if info, err := os.Stat(settings); err == nil {
		t.Errorf("%d bytes of the settings are left", info.Size())
	}
	if out, err := run(`exec "$0" setup`); err != nil || out != "wrote "+settings+"\n" {
		t.Errorf("with room it ends with %v and\n%s", err, out)
	}
	if out, err := run(`exec "$0" setup`); err == nil || strings.Count(out, "exists already") != 2 {
		t.Errorf("then it ends with %v and\n%s", err, out)
	}
}

func TestLicences(t *testing.T) {
	const file = "licenses/MODULES.txt"
	names := map[string][]string{} // of the modules, by the text
	for _, system := range []string{"linux", "darwin"} {
		cmd := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Dir}}{{end}}{{end}}", ".")
		cmd.Env = append(os.Environ(), "GOOS="+system, "CGO_ENABLED=0")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list: %v", err)
		}
		for line := range strings.Lines(string(out)) {
			name, dir, _ := strings.Cut(strings.TrimSpace(line), "\t")
			texts, _ := filepath.Glob(filepath.Join(dir, "LICEN[CS]E*"))
			notices, _ := filepath.Glob(filepath.Join(dir, "NOTICE*"))
			if len(texts) == 0 {
				t.Errorf("%s has no licence", name)
			}
			for _, path := range append(texts, notices...) {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				text := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
				names[text] = append(names[text], name)
				if name == "golang.org/x/sys" {
					names[text] = append(names[text], "Go") // is under the same one, but is not always installed with it
				}
			}
		}
	}
	var parts []string
	for text, of := range names {
		slices.Sort(of)
		parts = append(parts, strings.Join(slices.Compact(of), "\n")+"\n\n"+text+"\n")
	}
	slices.Sort(parts)
	want := "The modules that heka is built with, and Go itself, with their licences.\n\n" + strings.Join(parts, "\n"+strings.Repeat("-", 80)+"\n\n")
	if !strings.Contains(want, "\nGo\n") {
		t.Error("the licence of Go is not there")
	}
	if os.Getenv("WRITE_LICENCES") != "" {
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(want), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != want {
		t.Errorf("%s is not what the modules have (%v): WRITE_LICENCES=1 go test -run TestLicences . writes it", file, err)
	}

	// All of them have to be in what is released.
	released := map[string]bool{}
	config, err := os.ReadFile(".goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(config), "\n") {
		if pattern, ok := strings.CutPrefix(line, "      - "); ok {
			paths, _ := filepath.Glob(pattern)
			for _, path := range paths {
				released[path] = true
			}
		}
	}
	err = filepath.WalkDir(".", func(path string, f fs.DirEntry, err error) error {
		if err == nil && f.IsDir() && f.Name() == ".git" {
			return fs.SkipDir
		}
		if err == nil && !f.IsDir() && (f.Name() == "LICENSE" || filepath.Base(filepath.Dir(path)) == "licenses") && !released[path] {
			t.Errorf("%s is not in the archive of a release", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

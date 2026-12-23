package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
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
	const typed = ":w! typed\r:q!\r"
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
		said := inTerminal(t, dir, c.command, "NORMAL", typed)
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

// inTerminal runs a command of the shell in a terminal, types something once it shows a
// text, and returns all that it wrote. $HEKA is heka.
func inTerminal(t *testing.T, dir, command, shows, typed string) string {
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
	if _, err := io.WriteString(keys, typed); err != nil {
		t.Fatal(err)
	}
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

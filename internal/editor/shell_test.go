package editor

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// shellTest has a file open, and commands run by sh.
func shellTest(t *testing.T, name, s string) *Editor {
	t.Helper()
	t.Setenv("SHELL", "/bin/sh")
	project(t, name+"="+s)
	return openTest(t, name)
}

// shellRan waits for the command to end.
func shellRan(t *testing.T, e *Editor) {
	t.Helper()
	until(t, e, "done", func() bool { return e.shellRun == nil })
}

func TestPipe(t *testing.T) {
	for _, c := range []struct{ in, keys, cmd, want, sel string }{
		{"b\nc\na\n", "%", "sort", "a\nb\nc\n", "a\nb\nc\n"},
		{"b\nc\na", "%", "sort", "a\nb\nc\n", "a\nb\nc\n"}, // sort ends the last line
		{"one two\n", "w", "tr a-z A-Z", "ONE two\n", "ONE "},
		{"one two\n", "e", "tr -d o", "ne two\n", "ne"},    // what echo ends stays as it was
		{"one\ntwo\n", "x", "printf x", "x\ntwo\n", "x\n"}, // a whole line stays one
		{"one\ntwo\n", "xC", "tr a-z A-Z", "ONE\nTWO\n", "TWO\n"},
		{"a\r\nb\r\n", "%", "cat", "a\r\nb\r\n", "a\r\nb\r\n"},
		{"x\n", "x", "printf 'caf\\351\\n'", "café\n", "café\n"},
		{"x\n", "x", "true", "", ""},
	} {
		e := shellTest(t, "f", c.in)
		feed(t, e, c.keys+"|"+c.cmd+"<ret>")
		shellRan(t, e)
		d, r := e.view.doc, e.view.sel.Primary()
		if got := d.text.String(); got != c.want {
			t.Errorf("%q %s | %s gives %q, want %q (%s)", c.in, c.keys, c.cmd, got, c.want, e.status)
		}
		if got := d.text.Text(r.From(), r.To()); got != c.sel {
			t.Errorf("%q %s | %s selects %q, want %q", c.in, c.keys, c.cmd, got, c.sel)
		}
		feed(t, e, "u")
		if got := d.text.String(); got != c.in && c.want != c.in {
			t.Errorf("undo gives %q", got)
		}
	}
	e := shellTest(t, "my file", "one\n")
	for keys, want := range map[string]string{
		"x|exit 3<ret>":                "exit 3: exit status 3",
		"x|echo no >&2; exit 1<ret>":   "echo no >&2; exit 1: no",
		"x|<ret>":                      "which command?",
		"x:pipe cat %<ret>":            "",
		":new<ret>x|cat %<ret>":        "% is the file in view, and this has none",
		":new<ret>:r !echo \\%<ret>":   "",
		":new<ret>:r !echo 'a\\'<ret>": "",
	} {
		feed(t, e, keys)
		if want != "" {
			shellRan(t, e)
			wantError(t, e, want)
		}
		shellRan(t, e)
	}
	// The file in view can have a space in it.
	e = shellTest(t, "my file", "one\n")
	feed(t, e, "x:pipe cat %<ret>")
	shellRan(t, e)
	if got := e.view.doc.text.String(); got != "one\n" {
		t.Errorf("cat %% gives %q (%s)", got, e.status)
	}
	// Output is not put in where the text has changed since.
	feed(t, e, "x|sleep 0.2; echo late<ret>ix<esc>")
	shellRan(t, e)
	wantError(t, e, "the text changed while the command ran")
	feed(t, e, "|sleep 0.2<ret>|cat<ret>")
	wantError(t, e, "sleep 0.2 is still running")
	shellRan(t, e)
	feed(t, e, ":xxd<ret>x|cat<ret>")
	wantError(t, e, "not while the file is shown in hex")
}

// Output that comes while the user does something else goes where it belongs, and leaves them
// to it.
func TestLateOutput(t *testing.T) {
	const wait = "until test -e go; do sleep 0.01; done; "
	for _, c := range []struct{ name, text, command, meanwhile, then, want, undone string }{
		{"inserting before it", "one\ntwo\n", "x|" + wait + "tr a-z A-Z<ret>", "i", "dd<esc>", "dd#[|ONE\n]#two\n", "#[|ONE\n]#two\n"},
		{"inserting after it", "one\ntwo\n", "x|" + wait + "tr a-z A-Z<ret>", "a", "dd<esc>", "#[ONE\ndd|]#two\n", "#[ONE\n|]#two\n"},
		{"inserting elsewhere", "b\na\nc x\n", "xx|" + wait + "sort<ret>", "jghlla", "dd<esc>", "a\nb\nc #[xdd|]#\n", "a\nb\nc #[x|]#\n"},
		{"inserting in a line that changes", "f( a,b )\nx\n", "%|" + wait + "sed 's/( a,b )/(a, b)/'<ret>", "gglli", "dd<esc>", "f(dd#[|a]#, b)\nx\n", "f(#[|a]#, b)\nx\n"},
		{"with several cursors", "b\na\nc\nd\n", "xx|" + wait + "sort<ret>", "jghCi", "dd<esc>", "a\nb\ndd#(|c)#\ndd#[|d]#\n", "a\nb\n#(|c)#\n#[|d]#\n"},
		{"reading while inserting", "one\ntwo\n", ":r !" + wait + "echo hi<ret>", "jghi", "dd<esc>", "one\nhi\ndd#[|t]#wo\n", "one\nhi\n#[|t]#wo\n"},
		{"deleting elsewhere", "b\na\nc\nd\n", "xx|" + wait + "sort<ret>", "jx", "d", "a\nb\n#[d|]#\n", ""},
		{"a count", "b\na\nc\nd\ne\n", "xx|" + wait + "sort<ret>", "jgh2", "x", "a\nb\n#[c\nd\n|]#e\n", ""},
		{"selecting", "b\na\ncde\n", "xx|" + wait + "sort<ret>", "jghvl", "l", "a\nb\n#[cde|]#\n", ""},
		{"a character to put there", "b\na\nc\n", "xx|" + wait + "sort<ret>", "r", "z", "#[z\nz\n|]#c\n", "#[a\nb\n|]#c\n"},
		{"typing a command", "b\na\nc\n", "xx|" + wait + "sort<ret>", ":3", "<ret>", "a\nb\n#[c|]#\n", ""},
		{"nothing", "b\na\nc\n", "xx|" + wait + "sort<ret>", "", "d", "#[c|]#\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := shellTest(t, "f", c.text)
			feed(t, e, c.command+c.meanwhile)
			if e.shellRun == nil {
				t.Fatalf("it is done already: %s", e.status)
			}
			writeTestFile(t, "go", "", 0o644)
			shellRan(t, e)
			feed(t, e, c.then)
			if got := shown(e); got != c.want {
				t.Errorf("there is %q, want %q (%s)", got, c.want, e.status)
			}
			if feed(t, e, "u"); c.undone != "" && shown(e) != c.undone {
				t.Errorf("undone it is %q, want %q", shown(e), c.undone)
			}
			if feed(t, e, "u"); c.undone != "" && e.view.doc.text.String() != c.text {
				t.Errorf("undone again it is %q", e.view.doc.text)
			}
		})
	}
}

func TestReadCommand(t *testing.T) {
	e := shellTest(t, "f", "one\ntwo\n")
	feed(t, e, ":r !printf 'a\\nb'<ret>")
	shellRan(t, e)
	if got := e.view.doc.text.String(); got != "one\na\nb\ntwo\n" {
		t.Errorf("there is %q (%s)", got, e.status)
	}
	if got, _ := e.Status(); got != "2 lines from printf 'a\\nb'" {
		t.Errorf("it says %q", got)
	}
	feed(t, e, ":r !echo %<ret>")
	shellRan(t, e)
	if line := e.view.doc.text.String(); !strings.Contains(line, "/f\n") {
		t.Errorf("%% is not the file: %q", line)
	}
	feed(t, e, ":r !<ret>")
	wantError(t, e, "which command?")
}

func TestShellTyped(t *testing.T) {
	e := shellTest(t, "f", "one\n")
	feed(t, e, ":!<ret>")
	wantError(t, e, "which command? As in :!make")
	feed(t, e, ":!echo % > out<ret>")
	r := e.TakeTerminalRun()
	if r == nil || r.what != "!echo "+e.view.doc.path+" > out" || r.Cmd.Args[0] != "/bin/sh" {
		t.Fatalf("it runs %+v", r)
	}
	feed(t, e, "!")
	if line, _ := e.prompt.Line(); line != "!" {
		t.Errorf("! asks %q", line)
	}
	feed(t, e, "<esc>")
	// What the command changes is read again.
	if err := r.Cmd.Run(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile("f", []byte("two\n"), 0o644)
	e.RanIn(r, nil)
	if got := e.view.doc.text.String(); got != "two\n" {
		t.Errorf("the file is not read again: %q", got)
	}
	if got, _ := e.Status(); got != r.what+": done" {
		t.Errorf("it says %q", got)
	}
	if from, items := e.completeTyped("!cat o", pathCompleter(), nil); from != 5 || len(items) != 1 || items[0] != "out" {
		t.Errorf("tab gives %d %q", from, items)
	}
}

func TestShellQuote(t *testing.T) {
	for in, want := range map[string]string{"/a/b.go": "/a/b.go", "/my file": "'/my file'", "/$x": "'/$x'", "/it's": "", `/a\b`: ""} {
		got, err := shellQuote(in)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%s gives %q, %v", in, got, err)
		}
	}
}

// What a command has started ends with it, when it is stopped or heka is left.
func TestStopShell(t *testing.T) {
	alive := func(pid int) bool { return syscall.Kill(pid, 0) == nil }
	for _, c := range []struct {
		name string
		stop func(e *Editor)
	}{
		{"typed", func(e *Editor) { feed(t, e, ":shell-stop<ret>") }},
		{"left", func(e *Editor) { e.StopShell() }},
	} {
		e := shellTest(t, "f", "one\n")
		feed(t, e, ":shell-stop<ret>")
		wantError(t, e, "no command is running")
		feed(t, e, "x|(trap '' TERM; sleep 60 & echo $! >pid.new; mv pid.new pid; wait; sleep 60); true<ret>")
		var pid int
		for enough := time.Now().Add(10 * time.Second); pid == 0 && time.Now().Before(enough); time.Sleep(10 * time.Millisecond) {
			data, _ := os.ReadFile("pid") // it is there once it is written
			pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		}
		if pid == 0 {
			t.Fatal("it never started")
		}
		feed(t, e, "x|cat<ret>")
		wantError(t, e, ":shell-stop stops it")
		c.stop(e)
		shellRan(t, e)
		wantError(t, e, "stopped")
		for enough := time.Now().Add(5 * time.Second); alive(pid) && time.Now().Before(enough); {
			time.Sleep(10 * time.Millisecond)
		}
		if alive(pid) {
			t.Errorf("%s: what it started still runs", c.name)
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		if got := e.view.doc.text.String(); got != "one\n" {
			t.Errorf("%s: the text is %q", c.name, got)
		}
	}
}

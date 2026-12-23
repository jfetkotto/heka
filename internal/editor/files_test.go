package editor

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/text"
)

func writeTestFile(t *testing.T, path, s string, mode fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func openTest(t *testing.T, paths ...string) *Editor {
	t.Helper()
	e := New(&fakeClipboard{}, nil, Options{})
	e.Resize(85, 21)
	for _, p := range paths {
		if err := e.Open(p); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func wantFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s has %q, want %q", filepath.Base(path), got, want)
	}
}

func wantError(t *testing.T, e *Editor, part string) {
	t.Helper()
	if msg, isErr := e.Status(); !isErr || !strings.Contains(msg, part) {
		t.Errorf("status is %q (error: %v), want an error with %q", msg, isErr, part)
	}
}

func TestSaveKeepsModeAndLink(t *testing.T) {
	dir := t.TempDir()
	file, link := filepath.Join(dir, "file"), filepath.Join(dir, "link")
	writeTestFile(t, file, "one\n", 0o751)
	if err := os.Symlink("file", link); err != nil {
		t.Fatal(err)
	}
	e := openTest(t, link)
	feed(t, e, "ix<esc>")
	if !e.view.doc.Modified() {
		t.Error("not modified after a change")
	}
	feed(t, e, ":w<ret>")
	if e.view.doc.Modified() {
		t.Error("modified after writing")
	}
	wantFile(t, file, "xone\n")
	if info, err := os.Lstat(link); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("the link is gone: %v %v", info, err)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o751 {
		t.Errorf("mode is %v", info.Mode())
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("files left behind: %v", entries)
	}
	feed(t, e, "u")
	if !e.view.doc.Modified() {
		t.Error("not modified after undoing what was written")
	}
}

func TestSaveKeepsHardLinks(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	writeTestFile(t, a, "one two\n", 0o644)
	if err := os.Link(a, b); err != nil {
		t.Skip(err)
	}
	e := openTest(t, a)
	feed(t, e, "wd:w<ret>")
	wantFile(t, a, "two\n")
	wantFile(t, b, "two\n")
}

func TestSaveReadOnly(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anything")
	}
	file := filepath.Join(t.TempDir(), "file")
	writeTestFile(t, file, "one\n", 0o444)
	e := openTest(t, file)
	feed(t, e, "xd:w<ret>")
	wantError(t, e, "permission denied")
	wantFile(t, file, "one\n")
	if !e.view.doc.Modified() {
		t.Error("taken as written")
	}
}

func TestSaveNewFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "new")
	e := openTest(t, file)
	feed(t, e, "ihello<esc>:w<ret>")
	wantFile(t, file, "hello\n") // a text file ends with a line end
	if e.view.doc.Modified() {
		t.Error("modified after writing")
	}
	info, _ := os.Stat(file)
	if info.Mode().Perm() != newFileMode() {
		t.Errorf("mode is %v, want %v", info.Mode(), newFileMode())
	}
}

// What cannot be written is not made ready for it either, and what git has is written as that
// is.
func TestSaveChangesNothingFirst(t *testing.T) {
	const old = "one  \ntwo"
	repository(t, "a="+old, "b=\n")
	writeTestFile(t, "a", "one  \nthree\n", 0o644)
	scratch := func() *Editor {
		e := gitTest(t, "b")
		feed(t, e, ":new<ret>ione  <ret>two<esc>")
		return e
	}
	side := func() *Editor {
		e := gitTest(t, "a")
		e.Resize(120, 30)
		feed(t, e, " gd")
		comparing(t, e)
		feed(t, e, "<C-w>h")
		return e
	}
	for name, c := range map[string]struct {
		open       func() *Editor
		keys, says string
	}{
		"a new document":             {scratch, ":w<ret>", "no file name"},
		"a new document with others": {scratch, ":wa<ret>", "no file name"},
		"what git has":               {side, ":w<ret>", "no file name"},
		"what git has, to nowhere":   {side, ":w no/where<ret>", "no such file"},
	} {
		t.Run(name, func(t *testing.T) {
			e := c.open()
			d := e.view.doc
			steps := d.history.Len()
			feed(t, e, c.keys)
			wantError(t, e, c.says)
			if got := d.text.String(); got != old || d.history.Len() != steps || d.path != "" {
				t.Errorf("there is %q as %q, and %d steps to undo, not %d", got, d.path, d.history.Len(), steps)
			}
		})
	}
	e := side()
	feed(t, e, ":w was<ret>")
	wantStatus(t, e, "was written")
	wantFile(t, "was", old)
	feed(t, e, "gex:w<ret>") // it is a file like any other now
	wantStatus(t, e, "was written")
	if d := e.view.doc; d.fixed || d.path == "" {
		t.Errorf("%s cannot be changed", d.Name())
	}
}

// A panel that is written would be a file from then on.
func TestSavePanel(t *testing.T) {
	project(t, "a=foo\n", "b=foo\n")
	for name, open := range map[string]func() *Editor{
		"explorer": func() *Editor { return explorerTest(t, "a") },
		"quicklist": func() *Editor {
			e := quickTest(t, "foo", "a")
			feed(t, e, "<C-w>j")
			return e
		},
	} {
		e := open()
		d, views := e.view.doc, shownNames(e)
		was := d.text.String()
		for _, keys := range []string{":w<ret>", ":w new<ret>", ":w! new<ret>", ":wq<ret>", ":wq new<ret>"} {
			e.clearStatus()
			feed(t, e, keys)
			wantError(t, e, "this is a list of files")
			if got := d.text.String(); got != was || d.path != "" || !d.fixed || d.history.Len() > 0 || shownNames(e) != views {
				t.Errorf("%s: after %s it is %q as %q, in %s", name, keys, got, d.path, shownNames(e))
			}
		}
		if _, err := os.Lstat("new"); err == nil {
			t.Errorf("%s: it is written", name)
		}
		feed(t, e, "<A-u>")
	}
}

func TestSaveNoticesOtherChanges(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	writeTestFile(t, file, "one\n", 0o644)
	e := openTest(t, file)
	feed(t, e, "ix<esc>")
	writeTestFile(t, file, "other text\n", 0o644)
	feed(t, e, ":w<ret>")
	wantError(t, e, "changed on disk")
	wantFile(t, file, "other text\n")

	feed(t, e, ":reload<ret>")
	wantError(t, e, "not written")
	feed(t, e, ":reload!<ret>")
	if got := e.view.doc.text.String(); got != "other text\n" || e.view.doc.Modified() {
		t.Errorf("after reloading: %q, modified %v", got, e.view.doc.Modified())
	}
	feed(t, e, "u")
	if got := e.view.doc.text.String(); got != "xone\n" || !e.view.doc.Modified() {
		t.Errorf("after undoing it: %q, modified %v", got, e.view.doc.Modified())
	}
	feed(t, e, ":w<ret>")
	wantFile(t, file, "xone\n")

	writeTestFile(t, file, "again changed\n", 0o644)
	feed(t, e, ":w!<ret>")
	wantFile(t, file, "xone\n")
}

func TestSaveAs(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	writeTestFile(t, b, "keep\n", 0o644)
	e := openTest(t)
	feed(t, e, "ihi<esc>")
	typed := func(s string) {
		t.Helper()
		e.status = ""
		e.fail(e.runTyped(s))
	}
	typed("w " + b)
	wantError(t, e, "exists")
	wantFile(t, b, "keep\n")
	if e.view.doc.path != "" {
		t.Errorf("a failed write changed the name to %s", e.view.doc.path)
	}
	typed("w " + a)
	wantFile(t, a, "hi\n")
	if e.view.doc.path != a {
		t.Errorf("the name is %s", e.view.doc.path)
	}
	typed("w! " + b)
	wantFile(t, b, "hi\n")
}

func TestBuffers(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	writeTestFile(t, a, "1\n2\n3\n", 0o644)
	writeTestFile(t, b, "b", 0o644)
	e := openTest(t, a, b)
	name := func(want string) {
		t.Helper()
		if got := filepath.Base(e.view.doc.path); got != want {
			t.Errorf("showing %s, want %s", got, want)
		}
	}
	if len(e.docs) != 2 {
		t.Errorf("%d documents: the empty one should be gone", len(e.docs))
	}
	name("b")
	feed(t, e, "gn")
	name("a")
	feed(t, e, "jjix<esc>ga")
	name("b")
	feed(t, e, "ix<esc>gp")
	name("a")
	if got := shown(e); got != "1\n2\nx#[|3]#\n" {
		t.Errorf("the selection was not kept: %q", got)
	}
	feed(t, e, ":q<ret>")
	wantError(t, e, "not written")
	feed(t, e, ":bc<ret>")
	wantError(t, e, "not written")
	feed(t, e, ":wa<ret>")
	wantFile(t, a, "1\n2\nx3\n")
	wantFile(t, b, "xb\n")
	feed(t, e, ":bc<ret>")
	name("b")
	feed(t, e, "ga")
	wantError(t, e, "no other buffer")
	feed(t, e, ":bc<ret>")
	if e.view.doc.path != "" || len(e.docs) != 1 {
		t.Errorf("after closing all: %s, %d documents", e.view.doc.path, len(e.docs))
	}
	feed(t, e, ":q<ret>")
	if !e.Quit() {
		t.Error("did not quit")
	}
}

func TestOpenTwice(t *testing.T) {
	a := filepath.Join(t.TempDir(), "a")
	writeTestFile(t, a, "a\n", 0o644)
	e := openTest(t, a, a)
	if len(e.docs) != 1 {
		t.Errorf("%d documents", len(e.docs))
	}
	if err := e.Open(t.TempDir()); err == nil {
		t.Error("opened a directory")
	}
}

func TestDetect(t *testing.T) {
	for _, c := range []struct{ text, eol, indent string }{
		{"", "\n", "\t"},
		{"a\r\nb\r\n", "\r\n", "\t"},
		{"a\n  b\n    c\n  d\n", "\n", "  "},
		{"a\n    b\n        c\n", "\n", "    "},
		{"/*\n * x\n */\na\n\tb\n", "\n", "\t"},
	} {
		e := newTest(t, "#[|]#"+c.text)
		if d := e.view.doc; d.eol != c.eol || d.indent != c.indent {
			t.Errorf("%q: %q and %q, want %q and %q", c.text, d.eol, d.indent, c.eol, c.indent)
		}
	}
}

func TestDefaultIndent(t *testing.T) {
	for _, c := range []struct{ name, text, indent string }{
		{"a.sv", "", "  "},
		{"a.yaml", "a: 1\n", "  "},
		{"a.go", "", "\t"},
		{"a.sv", "module a;\n\twire b;\n", "\t"},
		{"a.sv", "module a;\n    wire b;\n", "    "},
		{"a", "", "\t"},
	} {
		file := filepath.Join(t.TempDir(), c.name)
		writeTestFile(t, file, c.text, 0o644)
		if got := openTest(t, file).view.doc.indent; got != c.indent {
			t.Errorf("%s with %q: %q, want %q", c.name, c.text, got, c.indent)
		}
	}
}

func TestDifference(t *testing.T) {
	for _, c := range [][2]string{
		{"", ""}, {"a", "a"}, {"", "a"}, {"a", ""}, {"aa", "aaa"}, {"aaa", "aa"},
		{"abc", "axc"}, {"é", "è"}, {"xéy", "xèy"}, {"日", "本"}, {"aba", "a"},
	} {
		e := newTest(t, "#[|]#"+c[0])
		e.changeLines(difference(c[0], c[1]))
		if got := e.view.doc.text.String(); got != c[1] {
			t.Errorf("%q to %q gives %q", c[0], c[1], got)
		}
	}
}

// A file with another time but the same text was not changed, and is written without a word.
func TestWriteTouched(t *testing.T) {
	project(t, "a=1\n")
	e := openTest(t, "a")
	feed(t, e, "Ax<esc>")
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes("a", later, later); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":w<ret>")
	if got := onDisk(t, "a"); got != "1x\n" {
		t.Errorf("the file has %q", got)
	}
	feed(t, e, "Ay<esc>")
	writeTestFile(t, "a", "2x\n", 0o644) // as long as it was
	if err := os.Chtimes("a", later, later); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":w<ret>")
	if got := onDisk(t, "a"); got != "2x\n" {
		t.Errorf("what something else wrote became %q", got)
	}
}

func TestFilesThere(t *testing.T) {
	project(t, "a=1\n", "b=2\n", "d/c=3\n")
	if got := filesThere([]string{"b", "none", "d", "a"}, time.Minute); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("there are %q", got)
	}
	if got := filesThere([]string{"b"}, 0); len(got) > 1 {
		t.Errorf("there are %q", got)
	}
}

func TestSaveLongName(t *testing.T) {
	t.Chdir(t.TempDir())
	name := strings.Repeat("n", 250)
	writeTestFile(t, name, "one\n", 0o644)
	e := openTest(t, name)
	feed(t, e, "ix<esc>:w<ret>")
	wantFile(t, name, "xone\n")
}

func TestSaveLinkToNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("dir", 0o755); err != nil {
		t.Fatal(err)
	}
	for link, to := range map[string]string{"dir/link": "../dir/other", "other": "target", "round": "round"} {
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("dir/link", "first"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../target", "dir/other"); err != nil {
		t.Fatal(err)
	}
	e := openTest(t, "first")
	feed(t, e, "ix<esc>:w<ret>")
	wantFile(t, "target", "x\n")
	for _, link := range []string{"first", "dir/link", "dir/other"} {
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s is no link any more: %v", link, err)
		}
	}
	if linkedTo("round") == "" { // it only has to come to an end
		t.Error("a link to itself leads nowhere")
	}
}

// If the new text cannot be written, for example as the disk is full, the old one is still there.
func TestOverwriteFails(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "a", "what was there\n", 0o644)
	full := errors.New("full")
	err := overwriteWith("a", func(f *os.File) error {
		if _, err := f.WriteString("par"); err != nil {
			return err
		}
		return full
	})
	if !errors.Is(err, full) {
		t.Errorf("the error is %v", err)
	}
	wantFile(t, "a", "what was there\n")
	if err := overwrite("a", text.New("new\n")); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "a", "new\n")
	if files, _ := os.ReadDir("."); len(files) != 1 {
		t.Errorf("there are %d files left", len(files))
	}
}

// A pipe gets the text, and stays one. Without a program that reads from it there is no waiting.
func TestWriteToPipe(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := syscall.Mkfifo("pipe", 0o600); err != nil {
		t.Skip(err)
	}
	e := openTest(t)
	feed(t, e, "ione<esc>:w! pipe<ret>")
	wantError(t, e, "nothing reads from this pipe")
	r, err := os.OpenFile("pipe", os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, c := range [][2]string{{":w! pipe<ret>", "one\n"}, {"ggix<esc>:w<ret>", "xone\n"}} {
		feed(t, e, c[0])
		if s, isErr := e.Status(); isErr {
			t.Errorf("after %s it says %q", c[0], s)
		}
		got := make([]byte, 100)
		if n, err := r.Read(got); err != nil || string(got[:n]) != c[1] {
			t.Errorf("after %s the pipe gives %q, %v", c[0], got[:n], err)
		}
	}
	if info, err := os.Lstat("pipe"); err != nil || info.Mode()&fs.ModeNamedPipe == 0 {
		t.Errorf("it is no pipe any more: %v", err)
	}

	// What is more than there is room for goes on as it is read, for a while.
	large := strings.Repeat("0123456789abcde\n", 1<<16)
	if err := writePipe("pipe", text.New(large), 50*time.Millisecond); err != errPipeFull {
		t.Errorf("with nobody that goes on to read the error is %v", err)
	}
	read := make(chan int)
	go func() {
		n := 0
		for b := make([]byte, 1<<16); n < len(large); time.Sleep(time.Millisecond) {
			m, _ := r.Read(b)
			n += max(m, 0)
		}
		read <- n
	}()
	if err := writePipe("pipe", text.New(large), 10*time.Second); err != nil {
		t.Error(err)
	}
	<-read
}

// A file that may be written but not replaced is written in place.
func TestWriteWhatStays(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "a", "one\n", 0o640)
	// Only macOS has a way to that without being root.
	if out, err := exec.Command("chmod", "+a", "everyone deny delete", "a").CombinedOutput(); err != nil {
		t.Skipf("%v: %s", err, out)
	}
	defer func() { _ = exec.Command("chmod", "-N", "a").Run() }() // or the directory cannot be deleted
	e := openTest(t, "a")
	feed(t, e, "ix<esc>:w<ret>")
	if s, isErr := e.Status(); isErr {
		t.Errorf("it says %q", s)
	}
	wantFile(t, "a", "xone\n")
	if files, _ := os.ReadDir("."); len(files) != 1 {
		t.Errorf("there are %d files left", len(files))
	}
}

// What the servers change as a file is written is asked for by the name that it gets.
func TestSaveAsAsksForNewName(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n")
	e := withServers(t, testServer())
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	d := e.view.doc
	s, was := d.servers[0], d.uri
	serverDoes(s, "ask", "client/registerCapability", `{"registrations":[{"id":"1","method":"textDocument/willSaveWaitUntil"}]}`)
	wantAnswer(t, e, "null")
	answer(s, "textDocument/willSaveWaitUntil", "["+textEdit(0, 0, 0, "saved ")+"]")
	asked := func() string {
		all := map[string]json.RawMessage{}
		ask(t, s, "test/asked", nil, &all)
		return string(all["textDocument/willSaveWaitUntil"])
	}

	feed(t, e, ":w new.go<ret>")
	if got := onDisk(t, "new.go"); got != "saved one\n" {
		t.Errorf("written is %q", got)
	}
	if got := asked(); !strings.Contains(got, uriOf(t, "new.go")) {
		t.Errorf("it is asked %s", got)
	}
	wantSynced(t, d)
	if serverDoc(t, s, was).Open || serverDoc(t, s, was).Saved != 0 {
		t.Error("the old name is still open, or was saved")
	}

	// One that cannot be written keeps the name that it had.
	feed(t, e, ":w missing/x.go<ret>")
	if _, isErr := e.Status(); !isErr {
		t.Error("no error")
	}
	if d.Name() != "new.go" || d.uri != uriOf(t, "new.go") {
		t.Errorf("it is %s, %s", d.Name(), d.uri)
	}
	wantSynced(t, d)

	// A text without a name has the servers of the file that it becomes.
	feed(t, e, ":new<ret>itwo<esc>:w two.go<ret>")
	if got := onDisk(t, "two.go"); !strings.HasPrefix(got, "saved two") {
		t.Errorf("written is %q", got)
	}
	wantSynced(t, e.view.doc)
}

func TestWriteAllThatCanBe(t *testing.T) {
	dir := t.TempDir()
	a, b, c := filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "c")
	for _, path := range []string{a, b, c} {
		writeTestFile(t, path, "1\n", 0o644)
	}
	e := openTest(t, a, b, c)
	feed(t, e, "ix<esc>gnix<esc>gnix<esc>")
	writeTestFile(t, a, "of another program\n", 0o644)
	feed(t, e, ":new<ret>iy<esc>:wqa<ret>")
	wantFile(t, a, "of another program\n")
	wantFile(t, b, "x1\n")
	wantFile(t, c, "x1\n")
	wantError(t, e, "2 file(s) written, but not "+a+": ")
	wantError(t, e, "; [scratch]: ")
	if e.Quit() {
		t.Error("it quits with changes that are not written")
	}
}

// The time that it waits is for all files together.
func TestWriteAllWithoutAnswers(t *testing.T) {
	names := []string{"a.go", "b.go", "c.go", "d.go"}
	project(t, "go.mod=", "a.go=a\n", "b.go=b\n", "c.go=c\n", "d.go=d\n")
	e := withServers(t, testServer("deaf"))
	e.options.Languages = map[string]LanguageOptions{"go": {FormatOnSave: true, OrganiseImports: true}}
	for _, name := range names {
		feed(t, e, ":open "+name+"<ret>")
		until(t, e, "ready", allReady(e))
		feed(t, e, "ix<esc>")
	}
	began := time.Now()
	feed(t, e, ":wa<ret>")
	if took := time.Since(began); took > 2*savesLimit {
		t.Errorf("it took %v", took)
	}
	wantStatus(t, e, "4 file(s) written, but not formatted")
	for _, name := range names {
		wantFile(t, name, "x"+name[:1]+"\n")
	}
}

// Two documents of one file would write over each other, so there is never a second one.
func TestSaveAsOpenFile(t *testing.T) {
	for _, c := range []struct{ open, keys, want string }{
		{"b", ":w! b<ret>", "b is open"},
		{"b", ":w b<ret>", "b is open"},
		{"b", ":w! link<ret>", "b is open"}, // which leads to it
		{"new", ":w new<ret>", "new is open"},
	} {
		project(t, "a=a\n", "b=b\n")
		if err := os.Symlink("b", "link"); err != nil {
			t.Fatal(err)
		}
		e := openTest(t, c.open)
		feed(t, e, "ix<esc>:open a<ret>"+c.keys)
		wantError(t, e, c.want)
		if got := e.view.doc.Name(); got != "a" || len(e.docs) != 2 {
			t.Errorf("after %s it is %s, of %d documents", c.keys, got, len(e.docs))
		}
		wantFile(t, "b", "b\n")
		if _, err := os.Lstat("new"); err == nil {
			t.Errorf("%s has written it", c.keys)
		}
	}
	// Its own file is none of another document.
	project(t, "a=a\n")
	if err := os.Symlink("a", "link"); err != nil {
		t.Fatal(err)
	}
	e := openTest(t, "a")
	feed(t, e, "ix<esc>:w! link<ret>")
	wantFile(t, "a", "xa\n")
}

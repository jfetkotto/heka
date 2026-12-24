package disk

import (
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func parts(s ...string) Text { return slices.Values(s) }

// file makes one with a text and a mode, whatever the umask is.
func file(t *testing.T, path, s string, mode os.FileMode) {
	t.Helper()
	if err := errors.Join(os.WriteFile(path, []byte(s), 0o600), os.Chmod(path, mode)); err != nil {
		t.Fatal(err)
	}
}

func want(t *testing.T, path, s string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != s {
		t.Errorf("%s has %q, want %q (%v)", path, got, s, err)
	}
}

// write writes over a file that is there.
func write(t *testing.T, path, s string) {
	t.Helper()
	old, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(path, old, parts(s)); err != nil {
		t.Fatal(err)
	}
	want(t, path, s)
}

// If the new text cannot be written, for example as the disk is full, the old one is still there.
func TestOverwriteFails(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, "a", "what was there\n", 0o644)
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
	want(t, "a", "what was there\n")
	if err := overwrite("a", parts("new\n")); err != nil {
		t.Fatal(err)
	}
	want(t, "a", "new\n")
	if files, _ := os.ReadDir("."); len(files) != 1 {
		t.Errorf("there are %d files left", len(files))
	}
}

// What is more than a pipe has room for goes on as it is read, for a while.
func TestFullPipe(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := syscall.Mkfifo("pipe", 0o600); err != nil {
		t.Skip(err)
	}
	r, err := os.OpenFile("pipe", os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	large := strings.Repeat("0123456789abcde\n", 1<<16)
	if err := writePipe("pipe", parts(large), 50*time.Millisecond); err != errPipeFull {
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
	if err := writePipe("pipe", parts(large), 10*time.Second); err != nil {
		t.Error(err)
	}
	<-read
}

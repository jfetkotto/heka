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
	now, err := Write(path, old, false, parts(s))
	if err != nil {
		t.Fatal(err)
	}
	want(t, path, s)
	if there, err := os.Stat(path); err != nil || !os.SameFile(now, there) || now.Size() != there.Size() || !now.ModTime().Equal(there.ModTime()) {
		t.Errorf("%s is %v, and was written as %v (%v)", path, there, now, err)
	}
}

// What another program writes while the new text is made ready is not lost.
func TestChangedMeanwhile(t *testing.T) {
	for _, c := range []struct {
		name  string
		names int // of the file, as one with several is written in place
	}{{"replaced", 1}, {"in place", 2}, {"new", 0}} {
		t.Run(c.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			var old os.FileInfo
			if c.names > 0 {
				file(t, "a", "one\n", 0o644)
				old, _ = os.Stat("a")
			}
			if c.names > 1 {
				if err := os.Link("a", "b"); err != nil {
					t.Skip(err)
				}
			}
			changed := false
			text := func(yield func(string) bool) {
				if !changed && c.names < 2 { // it is written to a new file by now
					file(t, "a", "of another program\n", 0o644)
					changed = true
				}
				yield("two\n")
			}
			if c.names > 1 {
				file(t, "a", "of another program\n", 0o644)
				old2, _ := os.Stat("a")
				if old2.ModTime().Equal(old.ModTime()) && old2.Size() == old.Size() {
					t.Skip("it does not show")
				}
			}
			if _, err := Write("a", old, false, text); err != ErrChanged {
				t.Errorf("the error is %v", err)
			}
			want(t, "a", "of another program\n")
			if in, _ := os.ReadDir("."); len(in) != max(c.names, 1) {
				t.Errorf("there are %v", in)
			}
			changed = false
			if _, err := Write("a", old, true, text); err != nil {
				t.Error(err)
			}
			want(t, "a", "two\n")
		})
	}
}

// If the new text cannot be written, for example as the disk is full, the old one is still there.
func TestOverwriteFails(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, "a", "what was there\n", 0o644)
	full := errors.New("full")
	still := func() error { return nil }
	old, err := os.Stat("a")
	if err != nil {
		t.Fatal(err)
	}
	_, err = overwriteWith("a", old, still, func(f *os.File) error {
		if _, err := f.WriteString("par"); err != nil {
			return err
		}
		return full
	})
	if !errors.Is(err, full) {
		t.Errorf("the error is %v", err)
	}
	want(t, "a", "what was there\n")
	if _, err := overwrite("a", old, still, parts("new\n")); err != nil {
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
	pipe, err := r.Stat()
	if err != nil {
		t.Fatal(err)
	}
	large := strings.Repeat("0123456789abcde\n", 1<<16)
	if err := writePipe("pipe", pipe, parts(large), 50*time.Millisecond); err != errPipeFull {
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
	if err := writePipe("pipe", pipe, parts(large), 10*time.Second); err != nil {
		t.Error(err)
	}
	<-read
}

func TestReplacedWhileWriting(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, "a", "old", 0o644)
	file(t, "other", "new", 0o644)
	old, err := os.Stat("a")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes("other", old.ModTime(), old.ModTime()); err != nil {
		t.Fatal(err)
	}
	_, err = Write("a", old, false, func(yield func(string) bool) {
		if err := os.Rename("other", "a"); err != nil {
			t.Fatal(err)
		}
		yield("edit")
	})
	if err != ErrChanged {
		t.Errorf("write returned %v", err)
	}
	want(t, "a", "new")
}

func TestRegularFileReplacedByPipe(t *testing.T) {
	for _, when := range []string{"permission", "verification", "forced", "in place"} {
		t.Run(when, func(t *testing.T) {
			t.Chdir(t.TempDir())
			file(t, "a", "old", 0o644)
			if when == "in place" {
				if err := os.Link("a", "other"); err != nil {
					t.Fatal(err)
				}
			}
			old, err := os.Stat("a")
			if err != nil {
				t.Fatal(err)
			}
			if err := syscall.Mkfifo("pipe", 0o600); err != nil {
				t.Fatal(err)
			}
			during := when == "verification" || when == "forced"
			if !during {
				if err := os.Rename("pipe", "a"); err != nil {
					t.Fatal(err)
				}
			}
			done := make(chan error, 1)
			go func() {
				_, err := WriteChecked("a", old, when == "forced", func(yield func(string) bool) {
					if during {
						if err := os.Rename("pipe", "a"); err != nil {
							t.Error(err)
						}
					}
					yield("edit")
				}, func(*os.File) bool {
					t.Error("the replacement reached the content check")
					return false
				})
				done <- err
			}()
			select {
			case err := <-done:
				if err != ErrChanged {
					t.Errorf("write returned %v", err)
				}
			case <-time.After(2 * time.Second):
				// Let a blocked reader or writer return before leaving the directory.
				f, err := os.OpenFile("a", os.O_RDWR|syscall.O_NONBLOCK, 0)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				<-done
				t.Fatal("write blocked on the replacement pipe")
			}
		})
	}
}

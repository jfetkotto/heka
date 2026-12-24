package state

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

func sample(path, s string, at int64) *File {
	f := &File{Path: path, Time: time.Unix(at, 0), Line: 3, Column: 2, Row: 1, Full: true, Text: text.New(s)}
	c, err := edit.NewChangeSet(0, edit.Change{Text: s})
	if err != nil {
		panic(err)
	}
	f.Selection = edit.Select(0, edit.Point(len(s)))
	f.History.Record(f.Time, text.Rope{}, c, edit.Selection{}, f.Selection)
	return f
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	path := filepath.Join(dir, "file")
	if got := s.Load(path); got.Last != nil || got.Lost != nil || got.Elsewhere {
		t.Errorf("found %+v in an empty store", got)
	}
	s.Save(sample(path, "hello", 5))
	got := s.Load(path).Last
	if got == nil || got.Path != path || got.Text.String() != "hello" || got.Line != 3 || got.Column != 2 || got.Row != 1 ||
		got.Time.Unix() != 5 || got.Selection.Primary().Head != 5 || got.History.Len() != 1 {
		t.Errorf("loaded %+v", got)
	}
	if err := s.Close(); err != nil {
		t.Error(err)
	}
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if p != dir && info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s can be read by others: %v", p, info.Mode())
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}

func TestFolds(t *testing.T) {
	for _, full := range []bool{false, true} {
		for _, folds := range [][]Fold{nil, {{Line: 3, Count: 200, First: 1 << 63, Last: 7, All: 9}, {Line: 900, Count: 2}}} {
			f := sample("/a", "hello", 5)
			f.Full, f.Folded, f.Folds = full, true, folds
			data, _, err := f.encode(false)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decode(data)
			if err != nil || got.Full != full || !got.Folded || !slices.Equal(got.Folds, folds) || full && got.Text.String() != "hello" {
				t.Errorf("loaded %+v, %v", got, err)
			}
		}
	}
	// One from before there were folds does not say that none are closed.
	data, _, err := sample("/a", "hello", 5).encode(false)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decode(data); err != nil || got.Folded || !got.Full {
		t.Errorf("loaded %+v, %v", got, err)
	}
}

func TestSameFileThroughLink(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("file", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	s := Open(filepath.Join(dir, "state"))
	defer s.Close()
	s.Save(sample(filepath.Join(dir, "link"), "x", 1))
	if s.Load(filepath.Join(dir, "file")).Last == nil {
		t.Error("a link has a state of its own")
	}
}

// What is kept of a file is found again if that was made or deleted since, also by a path that
// goes through links.
func TestSameFileMadeSince(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("real", 0o755); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{"link": "real", "to-new": "link/new", "round": "about", "about": "round"} {
		if err := os.Symlink(to, name); err != nil {
			t.Skip(err)
		}
	}
	for _, path := range []string{"link/file", "to-new", "link/not/there"} {
		path, err := filepath.Abs(path)
		if err != nil {
			t.Fatal(err)
		}
		before := key(path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if key(path) != before {
			t.Errorf("%s has another state once it is there", path)
		}
	}
	if key("round") == key("link/file") {
		t.Error("links that go round lead to a file")
	}
}

// crash drops a store as the end of the process would.
func crash(s *Store) {
	s.Sync()
	if s.lock != nil {
		s.lock.Close()
	}
}

func TestRecovery(t *testing.T) {
	dir := t.TempDir()
	a, b := Open(dir), Open(dir)
	defer b.Close()
	a.Recovery(1, sample("/x", "one", 1))
	a.Recovery(2, sample("/x", "two", 2))
	a.Recovery(3, sample("/y", "other", 3))
	a.Sync()
	if got := b.Load("/x"); !got.Elsewhere || len(got.Lost) != 0 {
		t.Errorf("while it runs: %+v", got)
	}
	if got := a.Load("/x"); got.Elsewhere || len(got.Lost) != 0 {
		t.Errorf("its own: %+v", got)
	}
	crash(a)
	got := b.Load("/x")
	if got.Elsewhere || len(got.Lost) != 2 || got.Lost[0].Text.String() != "two" {
		t.Fatalf("after a crash: %+v", got)
	}
	b.Drop(got.Lost...)
	if got := b.Load("/x"); len(got.Lost) != 0 {
		t.Error("still there after Drop")
	}
	if got := b.Load("/y"); len(got.Lost) != 1 {
		t.Error("Drop took another file's")
	}
}

func TestForget(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	s.Recovery(1, sample("/x", "one", 1))
	s.Sync()
	s.Recovery(1, sample("/renamed", "one", 1))
	s.Recovery(2, sample("", "scratch", 1))
	s.Sync()
	s.Forget(1)
	s.Forget(2)
	s.Forget(7)
	if err := s.Close(); err != nil {
		t.Error(err)
	}
	for _, sub := range []string{"recovery", "sessions"} {
		if left, _ := os.ReadDir(filepath.Join(dir, sub)); len(left) > 0 {
			t.Errorf("left in %s: %v", sub, left)
		}
	}
}

// A disk that does not answer holds nobody up, and of each document only the latest is written
// once it does.
func TestSlowDisk(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	begun, release := make(chan struct{}), make(chan struct{})
	s.add(func() {
		close(begun)
		<-release
	})
	<-begun // or what there is to do before it would wait too
	const docs, times = 30, 10
	asked := make(chan struct{})
	go func() {
		defer close(asked)
		for i := range times {
			for id := range docs {
				s.Recovery(id, sample(fmt.Sprint("/", id), fmt.Sprint("text ", i), int64(i)))
			}
		}
		s.Forget(0)
	}()
	select {
	case <-asked:
	case <-time.After(10 * time.Second):
		t.Fatal("asking waits for the disk")
	}
	s.mu.Lock()
	if n := len(s.jobs); n > docs {
		t.Errorf("%d things wait for the disk", n)
	}
	s.mu.Unlock()
	close(release)
	crash(s)
	b := Open(dir)
	defer b.Close()
	if n := count(filepath.Join(dir, "recovery")); n != docs-1 {
		t.Errorf("%d files are there for %d documents", n, docs-1)
	}
	if got := b.Load("/1").Lost; len(got) != 1 || got[0].Text.String() != fmt.Sprint("text ", times-1) {
		t.Errorf("what was lost is %+v", got)
	}
}

func TestDamage(t *testing.T) {
	data, _, err := sample("/x", "hello", 1).encode(false)
	if err != nil {
		t.Fatal(err)
	}
	for i := range data {
		if _, err := decode(data[:i]); err == nil {
			t.Errorf("cut to %d bytes it still loads", i)
		}
		bad := append([]byte(nil), data...)
		bad[i] ^= 0x10
		_, _ = decode(bad) // some bytes of the gzip header mean nothing
	}
}

func TestLarge(t *testing.T) {
	f := sample("/x", string(make([]byte, maxSize+1)), 1)
	for _, must := range []bool{false, true} {
		data, whole, err := f.encode(must)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if got.Full != must || got.Line != 3 || got.History.Len() != 0 || must && got.Text.Len() != maxSize+1 || whole {
			t.Errorf("must %v: full %v, %d bytes", must, got.Full, got.Text.Len())
		}
	}
}

func TestNoDirectory(t *testing.T) {
	s := Open("/dev/null/heka")
	s.Save(sample("/x", "x", 1))
	if s.Load("/x").Last != nil {
		t.Error("loaded from nowhere")
	}
	if s.Err() == nil || s.Err() != nil {
		t.Error("the error should be given once")
	}
	s.Recovery(1, sample("/x", "x", 1))
	if s.Close() == nil {
		t.Error("no error from Recovery")
	}
}

func TestEncodings(t *testing.T) {
	f := sample("/a", "hello", 5)
	f.Encoding, f.Encoded, f.Switches = "utf-8", "utf-16le", []Switch{{1, "utf-16le", "utf-8"}}
	data, _, err := f.encode(true)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decode(data)
	if err != nil || got.Encoding != f.Encoding || got.Encoded != f.Encoded || !slices.Equal(got.Switches, f.Switches) {
		t.Errorf("read %+v, %v", got, err)
	}

	// Without a history there are no steps.
	f.Text = text.New(string(make([]byte, maxSize+1)))
	if data, _, err = f.encode(true); err != nil {
		t.Fatal(err)
	}
	if got, err = decode(data); err != nil || got.Encoding != f.Encoding || got.Switches != nil {
		t.Errorf("read encoding %q and switches %v, %v", got.Encoding, got.Switches, err)
	}
}

// What was recovered is there until all of it is kept in another way.
func TestRecovered(t *testing.T) {
	dir := t.TempDir()
	a := Open(dir)
	a.Recovery(1, sample("/x", "older", 1))
	a.Recovery(2, sample("/x", "newer", 2))
	a.Sync()
	crash(a)
	s := Open(dir)
	lost := s.Load("/x").Lost
	large := sample("/x", "newer"+string(make([]byte, maxSize+1)), 3)
	for _, c := range []struct {
		f    *File
		left int
	}{{large, 3}, {sample("/x", "newer!", 4), 2}} { // with this one, and the older
		s.Recovery(1, c.f, lost[0])
		s.Sync()
		if n := count(filepath.Join(dir, "recovery")); n != c.left {
			t.Errorf("%d files are left, want %d", n, c.left)
		}
	}
	crash(s)
}

// What was lost of a file is known by the step that has it, and goes with the file.
func TestLostElsewhere(t *testing.T) {
	dir := t.TempDir()
	a := Open(dir)
	a.Recovery(1, sample("/x", "older", 1))
	a.Recovery(2, sample("/x", "newer", 2))
	a.Sync()
	crash(a)
	s := Open(dir)
	defer s.Close()
	lost := s.Load("/x").Lost
	s.Move("/y", lost...)
	if n := len(s.Load("/x").Lost); n != 0 {
		t.Errorf("%d are found by the old path", n)
	}
	f := sample("/y", "newer", 3)
	f.Has(lost[0], 1)
	f.Has(lost[1], 2) // of which there is no such step
	s.Save(f)
	got := s.Load("/y")
	if len(got.Lost) != 2 || got.Lost[0].Text.String() != "newer" {
		t.Fatalf("by the new path there is %+v", got)
	}
	if step, ok := got.Last.StepOf(got.Lost[0]); step != 1 || !ok {
		t.Errorf("the newer is step %d: %v", step, ok)
	}
	if step, ok := got.Last.StepOf(got.Lost[1]); ok {
		t.Errorf("the older is step %d", step)
	}
	s.Drop(lost...)
	if n := len(s.Load("/y").Lost); n != 0 {
		t.Errorf("%d are left", n)
	}

	// Older versions wrote nothing of this, and stop reading before it.
	data, _, err := f.encode(true)
	if err != nil {
		t.Fatal(err)
	}
	for cut, want := range map[int]int{0: 2, 1 + 2*(2+len(f.others[0].name)): 0} {
		old, err := decode(cutTo(t, data, cut))
		if err != nil || len(old.others) != want {
			t.Errorf("without the last %d bytes there are %d: %v", cut, len(old.others), err)
		}
	}
}

// cutTo returns what is written without the last bytes of what is in it.
func cutTo(t *testing.T, data []byte, less int) []byte {
	t.Helper()
	z, err := gzip.NewReader(bytes.NewReader(data[len(magic):]))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	out.WriteString(magic)
	w := gzip.NewWriter(&out)
	if _, err := w.Write(b[:len(b)-less]); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// Package state keeps what is worth knowing about a file from one session to
// the next: where the cursor was, what can be undone, and changes that were
// never written because the editor did not get to end properly.
package state

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

// File is what is kept about a file.
type File struct {
	Path string // absolute, or "" for a document that has no file
	Time time.Time

	// Line, Column and Row are where the cursor was: the line, the bytes into
	// it, and the row of the window. They are for when there is no Full.
	Line, Column, Row int

	// Folds are those that are closed, if Folded says that this is known.
	Folded bool
	Folds  []Fold

	// Full is set if the rest is there too. Text is the text in effect in the
	// history, and not always what was saved.
	Full      bool
	Text      text.Rope
	Selection edit.Selection
	History   edit.History

	// Encoding is what the text is to be written in, and Encoded what the state of the
	// history that was saved is in on disk. Both are "" in files of older versions.
	Encoding, Encoded string
	Switches          []Switch

	others []other
	name   string // of the file in the store that has it, if it is one of Found.Lost
}

// other is a step in the history that has what another session lost, by the name of its file.
type other struct {
	name string
	step int
}

// Has notes that a step in the history has what another session lost, and that this can still
// be recovered by itself. Whoever finds both knows then that they are the same.
func (f *File) Has(lost *File, step int) { f.others = append(f.others, other{lost.name, step}) }

// StepOf returns the step in the history that has what another session lost, if there is one.
func (f *File) StepOf(lost *File) (step int, ok bool) {
	i := slices.IndexFunc(f.others, func(o other) bool { return o.name == lost.name && o.step <= f.History.Len() })
	if i < 0 {
		return 0, false
	}
	return f.others[i].step, true
}

// Switch is a step in the history with which the encoding changed.
type Switch struct {
	Step     int
	From, To string
}

// Fold is some lines that do not show but for the first. The first, the last and all
// of them are kept as sums of what is in them, to find them again in a file that has
// changed.
type Fold struct {
	Line, Count      int // the first line, and how many there are
	First, Last, All uint64
}

const (
	magic = "heka state 1\n"
	// maxSize is how large the text and the history can be together. Beyond
	// it the history is not kept, and the text only to recover it.
	maxSize = 32 << 20
	// maxRead keeps a damaged file from filling the memory.
	maxRead = 1 << 30
	// keepFor is how long a file is remembered after it was last open, and changes that
	// were lost and that nobody asked for.
	keepFor = 180 * 24 * time.Hour
	// leftFor is how old something has to be to be taken for what a crash left. A mark
	// is there for a moment before it is locked, and a file before it has its name.
	leftFor = 24 * time.Hour
)

// What a state file has after the place of the cursor.
const (
	hasText = 1 << iota
	hasFolds
)

// encode returns what to write, and whether the text and all of the history are in it. With
// must the text is, whatever its size.
func (f *File) encode(must bool) (data []byte, whole bool, err error) {
	full := f.Full && (must || f.Text.Len() <= maxSize)
	whole = full
	var rest []byte
	if full {
		sel := f.Selection.Append(nil)
		rest = f.History.Append(sel)
		if len(rest)+f.Text.Len() > maxSize {
			full, whole = must, false
			rest = new(edit.History).Append(sel)
		}
	}
	b := binary.AppendUvarint(nil, uint64(len(f.Path)))
	b = append(b, f.Path...)
	b = binary.AppendVarint(b, f.Time.UnixNano())
	for _, n := range []int{f.Line, f.Column, f.Row} {
		b = binary.AppendUvarint(b, uint64(n))
	}
	// This byte was only ever 0 or 1 in older versions. They take any other for 0, and
	// so do without what can be undone.
	var has byte
	if full {
		has |= hasText
	}
	if f.Folded {
		has |= hasFolds
	}
	b = append(b, has)
	if f.Folded {
		b = binary.AppendUvarint(b, uint64(len(f.Folds)))
		for _, x := range f.Folds {
			b = binary.AppendUvarint(b, uint64(x.Line))
			b = binary.AppendUvarint(b, uint64(x.Count))
			b = binary.BigEndian.AppendUint64(b, x.First)
			b = binary.BigEndian.AppendUint64(b, x.Last)
			b = binary.BigEndian.AppendUint64(b, x.All)
		}
	}
	if full {
		b = binary.AppendUvarint(b, uint64(f.Text.Len()))
		b = append(b, f.Text.String()...)
		b = append(b, rest...)
		// Older versions stop reading before this.
		str := func(s string) { b = append(binary.AppendUvarint(b, uint64(len(s))), s...) }
		str(f.Encoding)
		str(f.Encoded)
		switches, others := f.Switches, f.others
		if !whole {
			switches, others = nil, nil // there are no steps for them
		}
		b = binary.AppendUvarint(b, uint64(len(switches)))
		for _, x := range switches {
			b = binary.AppendUvarint(b, uint64(x.Step))
			str(x.From)
			str(x.To)
		}
		b = binary.AppendUvarint(b, uint64(len(others)))
		for _, x := range others {
			b = binary.AppendUvarint(b, uint64(x.step))
			str(x.name)
		}
	}

	var out bytes.Buffer
	out.WriteString(magic)
	z, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	if err != nil {
		return nil, false, err
	}
	if _, err := z.Write(b); err != nil {
		return nil, false, err
	}
	if err := z.Close(); err != nil {
		return nil, false, err
	}
	return out.Bytes(), whole, nil
}

var errFormat = errors.New("not a state file of this version of heka")

func decode(data []byte) (*File, error) {
	rest, ok := bytes.CutPrefix(data, []byte(magic))
	if !ok {
		return nil, errFormat
	}
	z, err := gzip.NewReader(bytes.NewReader(rest))
	if err != nil {
		return nil, err
	}
	// The checksum is only looked at when reading to the end.
	b, err := io.ReadAll(io.LimitReader(z, maxRead))
	if err != nil {
		return nil, err
	}

	bad := false
	number := func() int {
		v, n := binary.Uvarint(b)
		if n <= 0 || v > 1<<40 {
			bad = true
			return 0
		}
		b = b[n:]
		return int(v)
	}
	str := func() string {
		n := number()
		if n > len(b) {
			bad = true
			return ""
		}
		s := string(b[:n])
		b = b[n:]
		return s
	}
	f := &File{Path: str()}
	nano, n := binary.Varint(b)
	if bad || n <= 0 {
		return nil, errFormat
	}
	b = b[n:]
	f.Time = time.Unix(0, nano)
	f.Line, f.Column, f.Row = number(), number(), number()
	if bad || len(b) == 0 {
		return nil, errFormat
	}
	f.Full, f.Folded = b[0]&hasText != 0, b[0]&hasFolds != 0
	b = b[1:]
	if f.Folded {
		for range number() {
			x := Fold{Line: number(), Count: number()}
			if bad || len(b) < 24 {
				return nil, errFormat
			}
			x.First, x.Last, x.All = binary.BigEndian.Uint64(b), binary.BigEndian.Uint64(b[8:]), binary.BigEndian.Uint64(b[16:])
			b = b[24:]
			f.Folds = append(f.Folds, x)
		}
		if bad {
			return nil, errFormat
		}
	}
	if !f.Full {
		return f, nil
	}
	f.Text = text.New(str())
	if bad {
		return nil, errFormat
	}
	if f.Selection, b, err = edit.DecodeSelection(b, f.Text.Len()); err != nil {
		return nil, err
	}
	if f.History, b, err = edit.DecodeHistory(b, f.Text.Len()); err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return f, nil // from a version that did not keep encodings
	}
	f.Encoding, f.Encoded = str(), str()
	for range number() {
		f.Switches = append(f.Switches, Switch{number(), str(), str()})
		if bad {
			break
		}
	}
	if !bad && len(b) > 0 { // or it is from before there were any
		for range number() {
			f.others = append(f.others, other{step: number(), name: str()})
			if bad {
				break
			}
		}
	}
	if bad {
		return nil, errFormat
	}
	return f, nil
}

// Store is the directory the state is kept in. Writing happens on a goroutine
// of its own, in the order asked for, so that a slow disk does not hold up
// typing. Any number of things can wait for that.
//
// There are several kinds of files in it. files/ has one for each file that has
// been open. recovery/ has those for changes not written yet, of sessions that
// are running or that ended badly. sessions/ has an empty file for each
// session, which is locked for as long as the session runs: that is how the
// two are told apart, as a process number can be taken again. projects/ has what was
// open in each project, and in projects/named/ what the user gave a name.
type Store struct {
	dir  string
	done chan struct{}

	session string
	lock    *os.File       // nil until there is something to recover
	names   map[int]string // the recovery file of each document, if any

	mu     sync.Mutex
	more   *sync.Cond   // for the goroutine to wait on
	jobs   []*job       // those that were not begun yet
	latest map[int]*job // the last Recovery of each document, also if it was begun
	closed bool
	err    error        // the first one, until it is taken
	failed map[int]bool // the documents of which the last Recovery was not written
}

// job is something for the goroutine of the store to do.
type job struct{ do func() }

// DefaultDir returns the directory to keep state in.
func DefaultDir() (string, error) {
	if dir := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "heka"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "heka"), nil
}

// Open returns the store in a directory, which is created when needed.
func Open(dir string) *Store {
	s := &Store{
		dir:   dir,
		done:  make(chan struct{}),
		names: map[int]string{}, latest: map[int]*job{}, failed: map[int]bool{},
	}
	s.more = sync.NewCond(&s.mu)
	go s.work()
	s.add(s.prune)
	return s
}

// add has the goroutine of the store do something, after all that it was given before.
func (s *Store) add(do func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addLocked(do)
}

func (s *Store) addLocked(do func()) *job {
	if s.closed {
		panic("state: the store is closed") // or whoever waits for it would do so for ever
	}
	j := &job{do}
	s.jobs = append(s.jobs, j)
	s.more.Signal()
	return j
}

// next returns what is to be done now, and waits for it if need be. After Close there is an end.
func (s *Store) next() func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.jobs) == 0 {
		if s.closed {
			return nil
		}
		s.more.Wait()
	}
	j := s.jobs[0]
	s.jobs = slices.Delete(s.jobs, 0, 1)
	do := j.do
	j.do = nil // or what it keeps would stay in memory with latest
	return do
}

// takeBack removes the last Recovery of a document if that was not begun.
func (s *Store) takeBack(id int) {
	if i := slices.Index(s.jobs, s.latest[id]); i >= 0 {
		s.jobs = slices.Delete(s.jobs, i, i+1)
	}
	delete(s.latest, id)
}

func (s *Store) work() {
	defer close(s.done)
	for do := s.next(); do != nil; do = s.next() {
		worker.Do(do) // the next ones may be what keeps the changes
	}
}

// Close waits until all is written, and ends the session. Recovery files that
// were not forgotten stay, for the next session to find.
func (s *Store) Close() error {
	s.mu.Lock()
	s.closed = true
	s.more.Signal()
	s.mu.Unlock()
	<-s.done
	if s.lock != nil {
		os.Remove(s.lock.Name())
		s.lock.Close()
	}
	return s.Err()
}

// Err returns the first thing that went wrong since it was last called.
func (s *Store) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.err
	s.err = nil
	return err
}

func (s *Store) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil {
		s.err = err
	}
}

// Sync waits until all that was asked for so far is written.
func (s *Store) Sync() {
	ch := make(chan struct{})
	s.add(func() { close(ch) })
	<-ch
}

// key returns the name to keep a path under. Two names for one file, where one
// is a link to the other, have the same.
func key(path string) string {
	if path == "" {
		return "scratch"
	}
	const most = 40 // links to links, as they can go round
	sum := sha256.Sum256([]byte(resolved(path, most)))
	return hex.EncodeToString(sum[:16])
}

// resolved returns where a path leads if that has no links. It is the same before the file is
// made and after it was deleted, as far as what is there of the path can tell.
func resolved(path string, links int) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	dir := filepath.Dir(path)
	if dir == path {
		return path
	}
	dir = resolved(dir, links)
	path = filepath.Join(dir, filepath.Base(path))
	to, err := os.Readlink(path)
	if err != nil || links == 0 {
		return path
	}
	if !filepath.IsAbs(to) {
		to = filepath.Join(dir, to)
	}
	return resolved(to, links-1)
}

// Save keeps the state of a file. f must not be changed afterwards.
func (s *Store) Save(f *File) {
	s.add(func() { s.write(filepath.Join("files", key(f.Path)), f, false) })
}

// Recovery keeps the state of a document that has changes which are not
// written. id tells the documents of this session apart. What was recovered to that document is
// removed once all of its history is written, which has it even if the text goes on from there.
// An older state of the document that still waits to be written is not wanted any more.
func (s *Store) Recovery(id int, f *File, recovered ...*File) {
	names := namesOf(recovered)
	do := func() {
		whole, ok := s.recovery(id, f)
		if ok && whole {
			s.remove(names)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.failed[id] = !ok
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takeBack(id)
	s.latest[id] = s.addLocked(do)
}

// Failed reports whether what Recovery was last asked for could not be written.
func (s *Store) Failed(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failed[id]
}

// recovery returns what write does.
func (s *Store) recovery(id int, f *File) (whole, ok bool) {
	if s.lock == nil {
		if err := s.begin(); err != nil {
			s.fail(err)
			return false, false
		}
	}
	name := filepath.Join("recovery", key(f.Path)+"-"+s.session+"-"+hex.EncodeToString(binary.AppendUvarint(nil, uint64(id))))
	if whole, ok = s.write(name, f, true); !ok {
		return false, false
	}
	if old := s.names[id]; old != "" && old != name {
		os.Remove(filepath.Join(s.dir, old)) // it has another path now
	}
	s.names[id] = name
	return whole, true
}

// Forget removes what Recovery kept.
func (s *Store) Forget(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takeBack(id)
	s.addLocked(func() {
		if name := s.names[id]; name != "" {
			os.Remove(filepath.Join(s.dir, name))
			delete(s.names, id)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.failed, id)
	})
}

// begin marks the session as running.
func (s *Store) begin() error {
	dir := filepath.Join(s.dir, "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "")
	if err != nil {
		return err
	}
	// On a file system that has no locks, the worst is that another session
	// offers to recover what is still open in this one.
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	s.lock, s.session = f, filepath.Base(f.Name())
	return nil
}

// running reports whether a session is, and removes its mark if not.
func (s *Store) running(session string) bool {
	if s.lock != nil && session == s.session {
		return true
	}
	name := filepath.Join(s.dir, "sessions", session)
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); errors.Is(err, syscall.EWOULDBLOCK) {
		return true
	}
	os.Remove(name)
	return false
}

// write returns whether it is written, and if so whether all of the history is in it.
func (s *Store) write(name string, f *File, must bool) (whole, ok bool) {
	data, whole, err := f.encode(must)
	if err == nil {
		err = replaceFile(filepath.Join(s.dir, name), data, must)
	}
	if err != nil {
		s.fail(err)
	}
	return whole, err == nil
}

// tmpPrefix is what the names of files begin with that are not finished.
const tmpPrefix = ".tmp-"

// replaceFile writes a file so that there is always either the old one or the
// new one. With sync that also goes for when the computer stops, which takes longer.
func replaceFile(path string, data []byte, sync bool) error {
	// For no one else to read: it has text that was in the files.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), tmpPrefix+"*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err == nil && sync {
		err = tmp.Sync() // or the name can be on the disk before what is in it
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// Found is what there is about a file.
type Found struct {
	// Last is from when it was last closed or written, or nil.
	Last *File
	// Lost is from sessions that ended with changes not written, newest
	// first.
	Lost []*File
	// Elsewhere is set if a session that is running has changes to it.
	Elsewhere bool
}

// Load returns what is kept about a path.
func (s *Store) Load(path string) Found {
	var out Found
	ch := make(chan struct{})
	s.add(func() {
		defer close(ch)
		k := key(path)
		out.Last = s.read(filepath.Join("files", k))
		entries, _ := os.ReadDir(filepath.Join(s.dir, "recovery"))
		for _, e := range entries {
			rest, ok := strings.CutPrefix(e.Name(), k+"-")
			if !ok {
				continue
			}
			session, _, _ := strings.Cut(rest, "-")
			if s.running(session) {
				if session != s.session {
					out.Elsewhere = true
				}
				continue
			}
			name := filepath.Join("recovery", e.Name())
			if f := s.read(name); f != nil && f.Full {
				f.name = name
				out.Lost = append(out.Lost, f)
			}
		}
		slices.SortFunc(out.Lost, func(a, b *File) int { return b.Time.Compare(a.Time) })
	})
	<-ch
	return out
}

// Drop removes what was lost, once nobody can want it any more.
func (s *Store) Drop(lost ...*File) {
	if names := namesOf(lost); len(names) > 0 {
		s.add(func() { s.remove(names) })
	}
}

// Move has what was lost found by another path, as the file that it is of has that now.
func (s *Store) Move(path string, lost ...*File) {
	k := key(path)
	for _, f := range lost {
		from := f.name
		_, id, _ := strings.Cut(filepath.Base(from), "-")
		f.name = filepath.Join("recovery", k+"-"+id)
		to := f.name
		s.add(func() {
			if err := os.Rename(filepath.Join(s.dir, from), filepath.Join(s.dir, to)); err != nil && !errors.Is(err, os.ErrNotExist) {
				s.fail(err)
			}
		})
	}
}

// namesOf returns the files that some of Found.Lost came from.
func namesOf(lost []*File) (names []string) {
	for _, f := range lost {
		names = append(names, f.name)
	}
	return names
}

func (s *Store) remove(names []string) {
	for _, name := range names {
		os.Remove(filepath.Join(s.dir, name))
	}
}

// read returns nil for a file that is not there or makes no sense: losing the
// state must never keep a file from being opened.
func (s *Store) read(name string) *File {
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return nil
	}
	f, err := decode(data)
	if err != nil {
		return nil
	}
	return f
}

// Recent returns the paths of the files whose state was kept last, the latest
// first.
func (s *Store) Recent(most int) []string {
	var out []string
	ch := make(chan struct{})
	s.add(func() {
		defer close(ch)
		dir := filepath.Join(s.dir, "files")
		entries, _ := os.ReadDir(dir)
		times := map[string]time.Time{}
		for _, e := range entries {
			if info, err := e.Info(); err == nil && !strings.HasPrefix(e.Name(), ".") {
				times[e.Name()] = info.ModTime()
			}
		}
		names := slices.SortedFunc(maps.Keys(times), func(a, b string) int { return times[b].Compare(times[a]) })
		for _, name := range names[:min(len(names), most)] {
			if path := readPath(filepath.Join(dir, name)); path != "" {
				out = append(out, path)
			}
		}
	})
	<-ch
	return out
}

// readPath returns the path that a state file is about, or "". It reads no
// more than that, as the rest can be large.
func readPath(name string) string {
	f, err := os.Open(name)
	if err != nil {
		return ""
	}
	defer f.Close()
	head := make([]byte, len(magic))
	if _, err := io.ReadFull(f, head); err != nil || string(head) != magic {
		return ""
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		return ""
	}
	r := bufio.NewReader(z)
	n, err := binary.ReadUvarint(r)
	if err != nil || n > 1<<16 {
		return ""
	}
	path := make([]byte, n)
	if _, err := io.ReadFull(r, path); err != nil {
		return ""
	}
	return string(path)
}

// prune removes the state of files that have not been open for long, and of sessions
// without a name. It also removes changes that were lost as long ago, and what else is
// left of sessions that ended badly.
func (s *Store) prune() {
	for _, name := range []string{"", "files", projectsDir, filepath.Join(projectsDir, namedDir), "recovery", "sessions"} {
		dir := filepath.Join(s.dir, name)
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			age, old := time.Since(info.ModTime()), false
			switch {
			case strings.HasPrefix(e.Name(), tmpPrefix):
				old = age > leftFor
			case name == "files" || name == projectsDir:
				old = age > keepFor
			case name == "recovery":
				old = age > keepFor && !s.running(sessionOf(e.Name()))
			case name == "sessions":
				if age > leftFor {
					s.running(e.Name()) // which removes the mark if it is not
				}
			}
			if old {
				os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
}

// sessionOf returns the session that a recovery file is from.
func sessionOf(name string) string {
	_, rest, _ := strings.Cut(name, "-")
	session, _, _ := strings.Cut(rest, "-")
	return session
}

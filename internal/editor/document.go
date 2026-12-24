package editor

import (
	"cmp"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/editorconfig"
	"github.com/jfetkotto/heka/internal/hexdump"
	"github.com/jfetkotto/heka/internal/state"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/text"
)

// Document is a text being edited, and the file it is for.
type Document struct {
	seen int // when it was last in view, in the count that Editor has

	id      int    // tells it apart from others without a file
	path    string // absolute, or "" for one that has no file yet
	text    text.Rope
	history edit.History
	version int    // goes up with each change
	eol     string // "\n" or "\r\n"
	mixed   bool   // whether there were both in the file
	// encoding is what the file is to be written in, and encoded what it was read in.
	encoding, encoded charset.Encoding
	indent            string // one level of it
	tab               int    // how wide tabs are, or 0 if nothing says so
	indented          bool   // whether the text itself shows what indent is
	columns           columns
	lineSums          lineSums
	disk              diskState
	conf              editorconfig.Config // what the project says of it
	diskSum           uint64              // of what is in the file, for when only its time is another
	syntax            structure
	folded            folded
	git               gitState
	conflicts         conflicts
	commit            *commitDraft // if it is the message of one, or nil

	hex *hexView // if it shows the bytes, or nil
	// switches are the steps in the history that came with another encoding.
	switches []encodingSwitch
	lastHex  *hexdump.Layout // that it had when it last did, or nil

	output   bool          // whether it is what git said
	quick    *quicklist    // that it shows, or nil
	explorer *explorer     // the same
	swatches []syntax.Span // if it lists the colours of the theme, where each is shown
	fixed    bool          // whether it is what git has, and not to change
	loose    bool          // whether what it is compared to can have other line ends, as git sees none
	bare     bool          // whether to show nothing between the text, as it is compared

	title   string    // what to show for a name, if it is not for a file
	servers []*server // that it was given to
	uri     string    // what they know it as

	diagnostics []Diagnostic // in the order of the text
	past        []past       // the last versions that the servers were told of
	upkeep      []*upkeep    // what they are asked for as long as it is in view

	home string // the project that it was opened from, if a server led there

	// Where a view of it was, for when one comes back to it.
	sel edit.Selection
	top int

	last    edit.Selection // where the cursor was when the file was last closed
	hasLast bool
	visited *visited    // the change that was gone to last, or nil
	found   state.Found // what there was of it when it was opened
	unsaved []unsaved   // what :recover goes to, one after the other, the newest first
	told    bool        // whether the user knows of them
	kept    *keptState  // what the recovery file is to have, or nil
	// recovered is what the user has recovered, whose files go once it is kept again.
	recovered []*state.File
}

// unsaved is a version of a document that was lost, as a session ended without writing it. It
// stays on the disk until the user has recovered it, or has said not to want it.
type unsaved struct {
	step int // the revision, or -1 if the text is as it was and only the encoding was changed
	in   charset.Encoding
	from *state.File
	// foreign is set once the document is written by another name: then it can be recovered to
	// that, but is still there for the file that it was lost of.
	foreign bool
}

// keptState tells the states of a document apart that are to be recovered in another way.
type keptState struct {
	version  int
	path     string
	encoding charset.Encoding
}

func (d *Document) toKeep() keptState { return keptState{d.version, d.path, d.encoding} }

// diskState is what a file was like when it was last read or written, to
// notice that something else has changed it.
type diskState struct {
	exists  bool
	size    int64
	modTime time.Time
}

var sumSeed = maphash.MakeSeed()

// sumOf returns the sum of a file that has this in it.
func sumOf(t text.Rope) uint64 {
	var h maphash.Hash
	h.SetSeed(sumSeed)
	for s := range t.Chunks(0, t.Len()) {
		_, _ = h.WriteString(s) // which cannot fail
	}
	return h.Sum64()
}

// touched reports whether a file has the same in it as when it was last read or written,
// though it looks changed. Network file systems can give it another time later on, and so
// does going to another branch and back.
func (d *Document) touched(path string, now fs.FileInfo) bool {
	if !d.disk.exists || now.Size() != d.disk.size {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && maphash.Bytes(sumSeed, data) == d.diskSum
}

// errChanged is returned by save when the file on disk is not as it was left.
var errChanged = errors.New("the file has been changed on disk by something else")

const defaultIndent = "\t"

// lastID is counted by the goroutines that read what git has as well.
var lastID atomic.Int64

func newDocument() *Document {
	return &Document{id: int(lastID.Add(1)), eol: "\n", indent: defaultIndent}
}

// change makes a change that is in the history already.
func (d *Document) change(c edit.ChangeSet) {
	d.folded.change(d.text, c)
	old := d.text
	d.text = c.Apply(old)
	d.columns.change(old, d.text, c)
	d.syntax.change(c)
	d.git.change(c)
	for _, u := range d.upkeep {
		u.change(c)
	}
	if d.hex != nil {
		d.hex.since = d.hex.since.Compose(c)
	}
	d.last = d.last.Map(c)
	// It can be edited in one view while another that had it shows something else.
	d.sel = d.sel.Map(c)
	d.top = d.text.Line(c.MapPos(old.LineStart(min(d.top, old.Line(old.Len()))), edit.After))
	d.version++
}

// openDocument reads a file. One that does not exist gives an empty document
// that will create it.
func openDocument(path string) (*Document, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	d := newDocument()
	d.path = path
	if err := d.read(); err != nil {
		return nil, err
	}
	d.detectLanguage()
	return d, nil
}

// emptyDocument is for a file that is not there yet, whatever there is by that path now.
func emptyDocument(path string) *Document {
	d := newDocument()
	d.path = path
	d.detectLanguage()
	return d
}

// read sets the text to what is in the file.
func (d *Document) read() error {
	info, err := os.Stat(d.path)
	if errors.Is(err, fs.ErrNotExist) {
		d.text, d.disk = text.Rope{}, diskState{}
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", d.Name())
	}
	data, err := os.ReadFile(d.path)
	if err != nil {
		return err
	}
	d.diskSum = maphash.Bytes(sumSeed, data)
	s, in := charset.Decode(string(data))
	d.text, d.encoding, d.encoded = text.New(s), in, in
	d.disk = stateOf(info)
	d.detect()
	return nil
}

// detectLanguage sets the language by the file's name and first line.
func (d *Document) detectLanguage() {
	const enough = 200
	end := min(d.text.LineEnd(0), enough)
	d.syntax = structure{lang: syntax.Detect(d.path, d.text.Text(0, end)), asked: -1}
	d.findIndent()
}

func stateOf(info fs.FileInfo) diskState {
	return diskState{true, info.Size(), info.ModTime()}
}

// detectLineEnding finds the line ending that most lines have. A text of one line keeps what
// there was.
func (d *Document) detectLineEnding() {
	const look = 1000
	lf, crlf := 0, 0
	for line := range min(d.text.Lines()-1, look) {
		if d.text.Byte(d.text.LineEnd(line)) == '\r' {
			crlf++
		} else {
			lf++
		}
	}
	d.mixed = lf > 0 && crlf > 0
	if lf+crlf > 0 {
		d.eol = "\n"
	}
	if crlf > lf {
		d.eol = "\r\n"
	}
}

// detect finds the line ending and indentation that the text uses.
func (d *Document) detect() {
	d.detectLineEnding()
	d.findIndent()
}

// findIndent finds the indentation: what the project asks for, or else what the text has, or
// what is usual for the language.
func (d *Document) findIndent() {
	if d.hex != nil {
		return // it is about the text, and found when that is back
	}
	d.indent, d.tab = defaultIndent, d.conf.TabWidth
	const look = 1000
	tabs, spaces := 0, map[int]int{}
	last := 0
	for line := range min(d.text.Lines(), look) {
		start := d.text.LineStart(line)
		ws := leadingSpace(d.text, start, d.text.LineEnd(line))
		switch {
		case ws == "":
			last = 0
		case ws[0] == '\t':
			tabs++
		default:
			// A level is how much deeper a line is than the one before it.
			// One space more is a comment's star or an alignment.
			if step := len(ws) - last; step > 1 && step <= 8 {
				spaces[step]++
			}
			last = len(ws)
		}
	}
	best := 0
	for n, count := range spaces {
		if count > spaces[best] || count == spaces[best] && n < best {
			best = n
		}
	}
	d.indented = best > 0 || tabs > 0
	if best > 0 && spaces[best] > tabs {
		d.indent = strings.Repeat(" ", best)
	}
	if d.syntax.lang != nil && !d.indented {
		d.indent = d.syntax.lang.Level()
	}
	spaced := d.indent[0] == ' '
	switch {
	case d.conf.Style == "tab":
		d.indent = "\t"
	case spaced && d.conf.Size > 0:
		d.indent = strings.Repeat(" ", d.conf.Size)
	case d.conf.Style == "space" && !spaced:
		d.indent = strings.Repeat(" ", cmp.Or(d.conf.Size, d.TabWidth()))
	}
}

// knownDir is the working directory, and what PWD was when that was found out.
var knownDir struct {
	sync.Mutex
	pwd, dir string
}

// workDir returns the working directory. Names are shown each time that something is drawn,
// and os.Getwd looks at the disk, which can be a slow one at the other end of a network.
func workDir() (string, error) {
	k := &knownDir
	k.Lock()
	defer k.Unlock()
	if pwd := os.Getenv("PWD"); k.dir == "" || k.pwd != pwd {
		dir, err := os.Getwd()
		if err != nil {
			return "", err
		}
		k.pwd, k.dir = pwd, dir
	}
	return k.dir, nil
}

// nameOf returns the path to show for a file that need not be open.
func nameOf(path string) string { return (&Document{path: path}).Name() }

// Name returns the path to show: relative if it is below the working
// directory.
func (d *Document) Name() string {
	if d.title != "" && d.path == "" {
		return d.title
	}
	if d.path == "" {
		return "[scratch]"
	}
	if wd, err := workDir(); err == nil {
		if rel, err := filepath.Rel(wd, d.path); err == nil && filepath.IsLocal(rel) {
			return rel
		}
	}
	return d.path
}

// Path returns the absolute path, or "".
func (d *Document) Path() string { return d.path }

// Encoding returns the name of what the file is written in.
func (d *Document) Encoding() string { return d.encoding.String() }

// LineEnding returns lf or crlf, or mixed if the file had both.
func (d *Document) LineEnding() string {
	if d.mixed {
		return "mixed"
	}
	if d.eol == "\r\n" {
		return "crlf"
	}
	return "lf"
}

// Indentation returns what a level of indentation is made of.
func (d *Document) Indentation() string {
	if d.indent[0] == '\t' {
		return "tabs"
	}
	return fmt.Sprintf("%d spaces", len(d.indent))
}

// IndentWidth returns how many columns a level of indentation has.
func (d *Document) IndentWidth() int {
	if d.indent[0] == '\t' {
		return d.TabWidth()
	}
	return len(d.indent)
}

// TabWidth returns how many columns there are from one tab stop to the next.
func (d *Document) TabWidth() int { return cmp.Or(d.tab, tabWidth) }

// Text returns the text as it is now.
func (d *Document) Text() text.Rope { return d.text }

// Modified reports whether there are changes that are not in the file.
func (d *Document) Modified() bool {
	return d.history.Modified() || !d.encoding.Same(d.encoded) || d.hex != nil && d.hex.side.history.Modified()
}

// save writes the text to the document's file. Unless force is set, it does
// not if something else has changed the file.
func (d *Document) save(force bool) error {
	// Write to what a link points to, and leave the link.
	path := linkedTo(d.path)
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		info = nil
	case err != nil:
		return err
	case !force && info.Mode().IsRegular() && stateOf(info) != d.disk && !d.touched(path, info): // a pipe has nothing to lose
		return errChanged
	}
	t := d.text
	if d.hex != nil {
		t = text.New(string(d.hex.data))
	} else if !d.encoding.Same(charset.UTF8) { // or a copy is not needed
		data, err := d.encoding.Encode(t.String())
		if err != nil {
			return err
		}
		t = text.New(data)
	}
	if err := writeFile(path, info, t); err != nil {
		return err
	}
	d.encoded, d.diskSum = d.encoding, sumOf(t)
	if info, err = os.Stat(path); err != nil {
		return err
	}
	d.disk = stateOf(info)
	d.history.MarkSaved()
	return nil
}

// linkedTo returns the file that a path leads to, which need not be there yet.
func linkedTo(path string) string {
	const most = 40 // links to links, as they can go round
	for range most {
		if real, err := filepath.EvalSymlinks(path); err == nil {
			return real
		}
		to, err := os.Readlink(path)
		if err != nil {
			break
		}
		if !filepath.IsAbs(to) {
			dir := filepath.Dir(path)
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				dir = real // or .. would be of another one
			}
			to = filepath.Join(dir, to)
		}
		path = to
	}
	return path
}

// writeFile replaces the file's contents, so that a crash or a full disk
// leaves either the old or the new and never a part. old is nil if there is
// no such file yet.
func writeFile(path string, old fs.FileInfo, t text.Rope) (err error) {
	// The new text goes in a new file that then takes the name. That would
	// cut a file with several names off from its others, or change whose it
	// is, so such a file is written over instead.
	if old != nil {
		if old.Mode()&fs.ModeNamedPipe != 0 {
			return writePipe(path, t, pipeLimit)
		}
		st, ok := old.Sys().(*syscall.Stat_t)
		if !old.Mode().IsRegular() || ok && (st.Nlink > 1 || int(st.Uid) != os.Geteuid()) {
			return overwrite(path, t)
		}
		// Renaming over a file would get round its being read-only.
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		f.Close()
	}
	f, err := newBeside(path, old)
	if err != nil {
		if old != nil && errors.Is(err, fs.ErrPermission) {
			return overwrite(path, t) // the directory is not ours to add to
		}
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	if old == nil {
		err = f.Chmod(newFileMode())
	} else if e := takeAfter(f, path, old); e != nil {
		f.Close()
		os.Remove(f.Name())
		return overwrite(path, t)
	}
	if e := writeText(f, t); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil && old != nil {
		// Something can be mounted there, or an access list can keep it from being deleted.
		os.Remove(f.Name())
		return overwrite(path, t)
	}
	return err
}

// newBeside makes the file that is to take the place of another, or a new one if old is nil.
func newBeside(path string, old fs.FileInfo) (*os.File, error) {
	if old != nil {
		if f, err := emptyClone(path, old); err == nil {
			return f, nil
		}
	}
	return os.CreateTemp(filepath.Dir(path), ".heka-*") // with the name of the file it could be too long
}

// takeAfter gives a file the group, the attributes and the mode of the one whose place it is to
// take. Some of that can be forbidden even if it is so already, as in a clone.
func takeAfter(f *os.File, path string, old fs.FileInfo) error {
	now, err := f.Stat()
	if err != nil {
		return err
	}
	// The group a new file gets need not be the one that shares the old one.
	from, ok := old.Sys().(*syscall.Stat_t)
	if to, ok2 := now.Sys().(*syscall.Stat_t); ok && ok2 && from.Gid != to.Gid {
		if err := f.Chown(-1, int(from.Gid)); err != nil {
			return err
		}
	}
	if err := copyAttributes(path, f); err != nil {
		return err
	}
	if now, err = f.Stat(); err != nil || now.Mode().Perm() == old.Mode().Perm() {
		return err
	}
	return f.Chmod(old.Mode().Perm()) // last, as an access list comes with a mode
}

// pipeLimit is how long a program can take to read all that is written to a pipe.
const pipeLimit = 5 * time.Second

var errPipeFull = errors.New("the program that reads from this pipe does not go on")

// writePipe gives a text to the program that reads from a pipe. Without one, opening it in the
// usual way would wait for one, and the editor would too.
func writePipe(path string, t text.Rope, limit time.Duration) error {
	f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if errors.Is(err, syscall.ENXIO) {
		return errors.New("nothing reads from this pipe")
	}
	if err != nil {
		return err
	}
	defer f.Close()
	by := time.Now().Add(limit)
	_ = f.SetWriteDeadline(by) // macOS has none for pipes, and says at once that there is no room
	for s := range t.Chunks(0, t.Len()) {
		for s != "" {
			n, err := f.WriteString(s)
			switch s = s[n:]; {
			case errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, syscall.EAGAIN) && time.Now().After(by):
				return errPipeFull
			case errors.Is(err, syscall.EAGAIN):
				time.Sleep(time.Millisecond)
			case err != nil:
				return err
			}
		}
	}
	return nil
}

// overwrite writes to the file itself. What it had is kept in another one meanwhile, as there
// can be too little room for the new text.
func overwrite(path string, t text.Rope) error {
	return overwriteWith(path, func(f *os.File) error { return writeChunks(f, t) })
}

func overwriteWith(path string, write func(*os.File) error) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil {
		return err
	} else if !info.Mode().IsRegular() {
		return write(f) // a device has nothing to keep
	}
	kept, err := keepCopy(f, filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("nothing is written, as what is there cannot be kept meanwhile: %w", err)
	}
	defer kept.Close()
	if err := rewrite(f, write); err != nil {
		again := rewrite(f, func(f *os.File) error {
			if _, err := kept.Seek(0, io.SeekStart); err != nil {
				return err
			}
			_, err := io.Copy(f, kept)
			return err
		})
		if again != nil {
			return fmt.Errorf("%w: what was there is in %s", err, kept.Name())
		}
		os.Remove(kept.Name())
		return err
	}
	os.Remove(kept.Name())
	return nil
}

// keepCopy copies a file to one next to it, or if that cannot be to one for temporary files.
func keepCopy(f *os.File, dir string) (kept *os.File, err error) {
	const name = ".heka-before-*"
	if kept, err = os.CreateTemp(dir, name); err != nil {
		if kept, err = os.CreateTemp("", name); err != nil {
			return nil, err
		}
	}
	if _, err = io.Copy(kept, f); err == nil {
		err = kept.Sync()
	}
	if err != nil {
		kept.Close()
		os.Remove(kept.Name())
		return nil, err
	}
	return kept, nil
}

// rewrite has a function write all of a file, and makes sure that it is on the disk.
func rewrite(f *os.File, write func(*os.File) error) error {
	if err := f.Truncate(0); err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := write(f); err != nil {
		return err
	}
	return f.Sync()
}

// writeText writes the text, makes sure it is on the disk, and closes f.
func writeText(f *os.File, t text.Rope) error {
	err := writeChunks(f, t)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

func writeChunks(f *os.File, t text.Rope) error {
	for s := range t.Chunks(0, t.Len()) {
		if _, err := f.WriteString(s); err != nil {
			return err
		}
	}
	return nil
}

// newFileMode returns the permissions a new file gets. The only way to ask
// for the umask is to set it.
func newFileMode() fs.FileMode {
	mask := syscall.Umask(0)
	syscall.Umask(mask)
	return fs.FileMode(0o666 &^ mask)
}

// leadingSpace returns the spaces and tabs the text from a to b starts with.
func leadingSpace(t text.Rope, a, b int) string {
	end := a
	for end < b {
		if c := t.Byte(end); c != ' ' && c != '\t' {
			break
		}
		end++
	}
	return t.Text(a, end)
}

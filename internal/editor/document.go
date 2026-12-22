package editor

import (
	"cmp"
	"errors"
	"fmt"
	"hash/maphash"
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
	found   state.Found // what is yet to be dealt with of what was found
	unsaved int         // the revision that :recover goes to, or 0
	kept    int         // the version that the recovery file has, or 0
}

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
	d.text = c.Apply(d.text)
	d.syntax.change(c)
	d.git.change(c)
	for _, u := range d.upkeep {
		u.change(c)
	}
	if d.hex != nil {
		d.hex.since = d.hex.since.Compose(c)
	}
	d.last = d.last.Map(c)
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
	if d.path == "" {
		return errors.New("the document has no file name: give one, as in :w name")
	}
	// Write to what a link points to, and leave the link.
	path := d.path
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		info = nil
	case err != nil:
		return err
	case !force && stateOf(info) != d.disk && !d.touched(path, info):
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

// writeFile replaces the file's contents, so that a crash or a full disk
// leaves either the old or the new and never a part. old is nil if there is
// no such file yet.
func writeFile(path string, old fs.FileInfo, t text.Rope) (err error) {
	// The new text goes in a new file that then takes the name. That would
	// cut a file with several names off from its others, or change whose it
	// is, so such a file is written over instead.
	if old != nil {
		if st, ok := old.Sys().(*syscall.Stat_t); ok && (st.Nlink > 1 || int(st.Uid) != os.Geteuid()) {
			return overwrite(path, t)
		}
		// Renaming over a file would get round its being read-only.
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		f.Close()
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".heka-*")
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
	mode := newFileMode()
	if old != nil {
		mode = old.Mode().Perm()
	}
	if old != nil {
		// The group a new file gets need not be the one that shares this.
		if st, ok := old.Sys().(*syscall.Stat_t); ok {
			if e := f.Chown(-1, int(st.Gid)); e != nil {
				f.Close()
				os.Remove(f.Name())
				return overwrite(path, t)
			}
		}
	}
	err = f.Chmod(mode)
	if e := writeText(f, t); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func overwrite(path string, t text.Rope) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	return writeText(f, t)
}

// writeText writes the text, makes sure it is on the disk, and closes f.
func writeText(f *os.File, t text.Rope) error {
	var err error
	for s := range t.Chunks(0, t.Len()) {
		if _, err = f.WriteString(s); err != nil {
			break
		}
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return err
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

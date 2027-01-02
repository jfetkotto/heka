package editor

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/worker"
)

// beforeSave has the servers make the changes that they want in a file before it
// is written.
func (e *Editor) beforeSave(d *Document) error {
	first := e.formatForSave(d)
	for _, s := range d.servers {
		if s.client == nil || !s.ready {
			continue
		}
		s.client.WillSave(d.snapshot())
		if !s.client.ChangesOnSave() {
			continue
		}
		enc, version := s.client.Encoding(), d.version
		answer, err := e.waitFor(s, "textDocument/willSaveWaitUntil", lsp.WillSaveParams(d.snapshot()), saveLimit)
		var edits []lsp.TextEdit
		if err == nil {
			edits, err = lsp.ParseTextEdits(answer)
		}
		if err == nil {
			c, e2 := d.changeOf(enc, &version, edits)
			if err = e2; err == nil && !c.Empty() {
				e.changeWhole(d, c)
			}
		}
		first = cmp.Or(first, err)
	}
	return first
}

// fileChange is what is done to a file or to a directory. One that is made has no from, and one
// that is deleted has no to.
type fileChange struct {
	from, to string
	dir      bool
}

// fileOps are the names that the protocol has for that.
var fileOps = []string{"Create", "Rename", "Delete"}

func (c fileChange) op() string {
	switch {
	case c.from == "":
		return "Create"
	case c.to == "":
		return "Delete"
	}
	return "Rename"
}

// fileParams is what servers are told of files that are made, renamed or deleted.
func fileParams(files []fileChange) any {
	var all []any
	for _, f := range files {
		if f.op() == "Rename" {
			all = append(all, map[string]any{"oldUri": lsp.URI(f.from), "newUri": lsp.URI(f.to)})
		} else {
			all = append(all, map[string]any{"uri": lsp.URI(cmp.Or(f.from, f.to))})
		}
	}
	return map[string]any{"files": all}
}

// wants returns the files that a server is to hear of, of those that something is done to. when
// is will or did.
func (s *server) wants(when, op string, files []fileChange) []fileChange {
	var out []fileChange
	for _, f := range files {
		if s.client != nil && s.ready && f.op() == op && s.client.WantsFile(when+op, cmp.Or(f.from, f.to), f.dir) {
			out = append(out, f)
		}
	}
	return out
}

// willChangeFiles asks the servers what else is to change along with files, such as what imports
// them, and makes those changes. It returns how many there are, and in how many files. One that
// fails is not asked again, but others are.
func (e *Editor) willChangeFiles(wait time.Duration, files ...fileChange) (changes, changed int, err error) {
	for _, s := range e.servers.running {
		for _, op := range fileOps {
			about := s.wants("will", op, files)
			if len(about) == 0 {
				continue
			}
			n, in, failed := e.willChange(s, op, about, wait)
			changes, changed, err = changes+n, changed+in, cmp.Or(err, failed)
			if failed != nil {
				break
			}
		}
	}
	return changes, changed, err
}

func (e *Editor) willChange(s *server, op string, files []fileChange, wait time.Duration) (changes, changed int, err error) {
	asked := e.versions()
	answer, err := e.waitFor(s, "workspace/will"+op+"Files", fileParams(files), wait)
	if err != nil {
		return 0, 0, err
	}
	edits, err := lsp.ParseWorkspaceEdit(answer)
	if err == nil {
		// Nobody is asked about files that this changes, as that could go on without an end.
		e.applyWithin(0, s, asked, edits, func(n, in int, failed error) { changes, changed, err = n, in, failed })
	}
	return changes, changed, serverError(s, err)
}

// didChangeFiles tells the servers what was done to files.
func (e *Editor) didChangeFiles(files ...fileChange) {
	if len(files) == 0 {
		return
	}
	for _, s := range e.servers.running {
		for _, op := range fileOps {
			if about := s.wants("did", op, files); len(about) > 0 {
				s.client.Notify("workspace/did"+op+"Files", fileParams(about))
			}
		}
		if s.client != nil && s.ready {
			s.client.Look()
		}
	}
}

// moveFile gives the file another name. What the servers change because of that
// is not written yet, as with any change of theirs.
func (e *Editor) moveFile(arg string, force bool) error {
	d := e.view.doc
	if arg == "" {
		return errors.New("to where?")
	}
	if d.path == "" {
		return errors.New("the document has no file")
	}
	to, err := expandPath(arg)
	if err == nil {
		to, err = filepath.Abs(to)
	}
	if err != nil {
		return err
	}
	if info, err := os.Stat(to); err == nil && info.IsDir() {
		to = filepath.Join(to, filepath.Base(d.path))
	}
	err = e.movePath(d.path, to, force)
	if errors.Is(err, errExists) {
		return fmt.Errorf("%s exists: use :move! to replace it", arg)
	}
	return err
}

var errExists = errors.New("it exists already")

// movePath gives a file or a directory another path, and with it all that is open of it.
func (e *Editor) movePath(from, to string, force bool) error {
	if to == from {
		return errors.New("that is its name already")
	}
	if below(from, to) {
		return errors.New("a directory cannot go into itself")
	}
	for _, o := range e.docs {
		if o.path == to || below(to, o.path) && !below(from, o.path) {
			return fmt.Errorf("%s is open", o.Name())
		}
	}
	// A link is what is moved, and not what it leads to. A document can be without a file yet.
	was, fromErr := os.Lstat(from)
	if o, _ := e.docOrPath(from); errors.Is(fromErr, fs.ErrNotExist) && o == nil {
		return fmt.Errorf("%s is not there any more", nameOf(from))
	} else if fromErr != nil && !errors.Is(fromErr, fs.ErrNotExist) {
		return fromErr
	}
	move := fileChange{from, to, fromErr == nil && was.IsDir()}
	taken := func() bool {
		_, err := os.Lstat(to)
		return err == nil && !force && !sameButCase(from, to)
	}
	if taken() {
		return errExists
	}
	_, _, askErr := e.willChangeFiles(saveLimit, move)
	if taken() {
		return errExists // since then, as servers can take their time to answer
	}
	if fromErr == nil {
		if err := os.Rename(from, to); err != nil {
			return err
		}
	}
	e.movedFile(from, to)
	e.didChangeFiles(move)
	if askErr != nil {
		return fmt.Errorf("moved, but what refers to it may not be changed: %w", askErr)
	}
	e.say("%s is now %s", nameOf(from), nameOf(to))
	return nil
}

// What is new gets the permissions that programs ask for in general. The umask takes away from
// them what the user does not want others to have, such as writing by the group.
const (
	newDirMode  fs.FileMode = 0o777
	newFileMode fs.FileMode = 0o666
)

// createPath makes an empty file, or a directory, and the directories that it is to be in.
func (e *Editor) createPath(path string, dir bool) error {
	if _, err := os.Lstat(path); err == nil {
		return errExists
	}
	if o, _ := e.docOrPath(path); o != nil {
		return fmt.Errorf("%s is open, and :w writes it", o.Name())
	}
	_, _, askErr := e.willChangeFiles(saveLimit, fileChange{to: path, dir: dir})
	err := os.MkdirAll(filepath.Dir(path), newDirMode)
	if err == nil && dir {
		err = os.Mkdir(path, newDirMode)
	} else if err == nil {
		err = makeFile(path)
	}
	if err != nil {
		return err
	}
	e.outdateExplorer()
	e.didChangeFiles(fileChange{to: path, dir: dir})
	if askErr != nil {
		return fmt.Errorf("made, but the language server failed: %w", askErr)
	}
	return nil
}

// makeFile makes an empty file. Something else can have made it by now, which is not to be
// emptied.
func makeFile(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, newFileMode)
	if err != nil {
		return err
	}
	return f.Close()
}

// movedFile is called when a file, or a directory, has got another path.
func (e *Editor) movedFile(from, to string) {
	e.explorer.moved(from, to)
	e.outdateExplorer()
	e.places(func(p *place) { // those in what is open go by the document
		if p.doc == nil && within(from, p.path) {
			p.path = to + p.path[len(from):]
		}
	})
	for name, p := range e.marks {
		if m, ok := e.keptMark(name, p); ok && p.doc == nil && within(to, p.path) {
			e.store.MoveMark(m)
		}
	}
	for _, d := range e.docs {
		if d.path != from && !below(from, d.path) {
			continue
		}
		e.rename(d, to+d.path[len(from):], func() {
			if d.hex == nil {
				d.detectLanguage()
			}
			e.configure(d)
		})
		for _, u := range d.unsaved {
			if !u.foreign {
				e.store.Move(d.path, u.from)
			}
		}
		if !d.Modified() {
			e.keep(d) // its history goes by the path
		}
	}
}

// deleteFile deletes the file, which cannot be undone.
func (e *Editor) deleteFile(_ string, force bool) error {
	d := e.view.doc
	if d.path == "" || !d.disk.exists {
		return errors.New("the document has no file")
	}
	if !force {
		return fmt.Errorf("this cannot be undone: use :delete! to delete %s", d.Name())
	}
	m := &deleted{said: d.Name() + " is deleted"}
	if err := m.add(d.path, false); err != nil {
		return err
	}
	return e.deletePlanned(m)
}

// add remembers the entry before confirmation. Only a directory explicitly selected
// as such in the explorer may be removed recursively.
func (m *deleted) add(path string, dir bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.IsDir() != dir {
		return fmt.Errorf("%s changed on disk", nameOf(path))
	}
	m.dirs = m.dirs || dir
	m.all = append(m.all, fileChange{from: path, dir: dir})
	m.seen = append(m.seen, info)
	return nil
}

// atOnce is how many files are deleted while the user waits.
const atOnce = 100

// deletePlanned leaves large deletions to a worker to keep the editor responsive.
func (e *Editor) deletePlanned(m *deleted) error {
	if _, _, err := e.willChangeFiles(saveLimit, m.all...); err != nil {
		return err
	}
	m.later = m.dirs || len(m.all) > atOnce
	if !m.later {
		m.remove()
		m.apply(e)
		return m.err
	}
	e.deleteLater(m.remove, func() { m.apply(e) })
	return nil
}

// deleteLater has a worker delete something, and does the rest once that is done.
func (e *Editor) deleteLater(remove, then func()) {
	e.say("deleting…")
	e.deleting++
	messages := e.messages
	worker.Go(func() {
		defer func() { messages <- removed{then} }()
		remove()
	})
}

type removed struct{ then func() }

func (m removed) apply(e *Editor) {
	e.deleting--
	m.then()
}

// deleted is what there was to delete.
type deleted struct {
	all   []fileChange
	seen  []fs.FileInfo
	dirs  bool // whether there are directories
	later bool // whether a worker does it
	n     int  // how many are gone, the first ones
	err   error
	said  string
}

func (m *deleted) remove() {
	for i, f := range m.all {
		// A replacement can arrive while the user or a server is answering.
		info, err := os.Lstat(f.from)
		switch {
		case err != nil:
			m.err = err
		case !os.SameFile(m.seen[i], info) || m.seen[i].Mode().Type() != info.Mode().Type():
			m.err = fmt.Errorf("%s changed on disk", nameOf(f.from))
			return
		case f.dir:
			m.err = os.RemoveAll(f.from)
		default:
			m.err = os.Remove(f.from)
		}
		if m.err != nil && !errors.Is(m.err, fs.ErrNotExist) { // it can have been in one before
			return
		}
		m.err = nil
		m.n++
	}
}

func (m *deleted) apply(e *Editor) {
	var kept []string
	for _, f := range m.all[:m.n] {
		// While a worker is at it, what is open can be changed.
		kept = append(kept, e.closeDeleted(f.from, m.later)...)
	}
	e.didChangeFiles(m.all[:m.n]...)
	e.outdateExplorer()
	switch {
	case m.err != nil:
		e.fail(m.err)
	case len(kept) > 0:
		e.fail(fmt.Errorf("%s, but there are changes that are not written: %s", m.said, strings.Join(kept, ", ")))
	default:
		e.say("%s", m.said)
	}
}

// closeDeleted closes what was open of a file or a directory that is gone. It returns the names
// of those that stay, as they have changes, if there is to be any such. The explorer is for the
// caller to outdate, once for all that is deleted.
func (e *Editor) closeDeleted(path string, keep bool) (kept []string) {
	for _, d := range slices.Clone(e.docs) {
		if d.path != path && !below(path, d.path) {
			continue
		}
		if keep && d.Modified() {
			kept = append(kept, d.Name())
			continue
		}
		e.close(d)
	}
	return kept
}

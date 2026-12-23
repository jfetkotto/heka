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

// fileParams is what servers are told of a file that is made, renamed or deleted.
func fileParams(from, to string) any {
	f := map[string]any{"uri": lsp.URI(to)}
	if from != "" && to != "" {
		f = map[string]any{"oldUri": lsp.URI(from), "newUri": lsp.URI(to)}
	} else if to == "" {
		f = map[string]any{"uri": lsp.URI(from)}
	}
	return map[string]any{"files": []any{f}}
}

// fileOps has the names that the protocol has for what is done to files.
var fileOps = map[string]string{"create": "Create", "rename": "Rename", "delete": "Delete"}

// willChangeFiles asks the servers what else is to change along with a file, such
// as what imports it, and makes those changes.
func (e *Editor) willChangeFiles(op, from, to string, isDir bool) error {
	path := cmp.Or(from, to)
	for _, s := range e.servers.running {
		if s.client == nil || !s.ready || !s.client.WantsFile("will"+fileOps[op], path, isDir) {
			continue
		}
		asked := e.versions()
		answer, err := e.waitFor(s, "workspace/will"+fileOps[op]+"Files", fileParams(from, to), saveLimit)
		if err != nil {
			return err
		}
		files, err := lsp.ParseWorkspaceEdit(answer)
		if err != nil {
			return serverError(s, err)
		}
		e.applyEdits(s, asked, files, func(_, _ int, e error) { err = e })
		if err != nil {
			return serverError(s, err)
		}
	}
	return nil
}

// didChangeFiles tells the servers what was done to a file, or to a directory.
func (e *Editor) didChangeFiles(op, from, to string, isDir bool) {
	for _, s := range e.servers.running {
		if s.client == nil || !s.ready {
			continue
		}
		if s.client.WantsFile("did"+fileOps[op], cmp.Or(from, to), isDir) {
			s.client.Notify("workspace/did"+fileOps[op]+"Files", fileParams(from, to))
		}
		s.client.Look()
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
	// A link is what is moved, and not what it leads to.
	was, fromErr := os.Lstat(from)
	isDir := fromErr == nil && was.IsDir()
	taken := func() bool {
		there, err := os.Lstat(to)
		// A change of case is no other file.
		return err == nil && !force && !(fromErr == nil && os.SameFile(was, there) && strings.EqualFold(from, to))
	}
	if taken() {
		return errExists
	}
	askErr := e.willChangeFiles("rename", from, to, isDir)
	if taken() {
		return errExists // since then, as servers can take their time to answer
	}
	if fromErr == nil {
		if err := os.Rename(from, to); err != nil {
			return err
		}
	}
	e.movedFile(from, to)
	e.didChangeFiles("rename", from, to, isDir)
	if askErr != nil {
		return fmt.Errorf("moved, but what refers to it may not be changed: %w", askErr)
	}
	e.say("%s is now %s", (&Document{path: from}).Name(), (&Document{path: to}).Name())
	return nil
}

// createPath makes an empty file, or a directory, and the directories that it is to be in.
func (e *Editor) createPath(path string, dir bool) error {
	if _, err := os.Lstat(path); err == nil {
		return errExists
	}
	if o, _ := e.docOrPath(path); o != nil {
		return fmt.Errorf("%s is open, and :w writes it", o.Name())
	}
	askErr := e.willChangeFiles("create", "", path, dir)
	err := os.MkdirAll(filepath.Dir(path), 0o755)
	if err == nil && dir {
		err = os.Mkdir(path, 0o755)
	} else if err == nil {
		var f *os.File
		// Something else can have made it by now, which is not to be emptied.
		if f, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644); err == nil {
			err = f.Close()
		}
	}
	if err != nil {
		return err
	}
	e.outdateExplorer()
	e.didChangeFiles("create", "", path, dir)
	if askErr != nil {
		return fmt.Errorf("made, but the language server failed: %w", askErr)
	}
	return nil
}

// movedFile is called when a file, or a directory, has got another path.
func (e *Editor) movedFile(from, to string) {
	e.explorer.moved(from, to)
	e.outdateExplorer()
	for _, d := range e.docs {
		if d.path != from && !below(from, d.path) {
			continue
		}
		e.detach(d)
		d.path = to + d.path[len(from):]
		d.detectLanguage()
		e.configure(d)
		e.parse(d)
		e.attach(d)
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
	return e.deletePath(d.path, d.Name()+" is deleted")
}

// deletePath deletes a file, or a directory with all in it, and closes what was open of
// that. Of a link only the link goes.
func (e *Editor) deletePath(path, said string) error { return e.deletePaths([]string{path}, said) }

// deletePaths does that for several, and then says so. A directory can have so much in it that
// this is done on a worker, and later than when this returns.
func (e *Editor) deletePaths(paths []string, said string) error {
	m := &deleted{said: said}
	for _, path := range paths {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		m.dirs = m.dirs || info.IsDir()
		m.all = append(m.all, goneFile{path, info.IsDir()})
	}
	for _, f := range m.all {
		if err := e.willChangeFiles("delete", f.path, "", f.dir); err != nil {
			return err
		}
	}
	if !m.dirs {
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

type goneFile struct {
	path string
	dir  bool
}

// deleted is what there was to delete.
type deleted struct {
	all  []goneFile
	dirs bool // whether there are directories
	n    int  // how many are gone, the first ones
	err  error
	said string
}

func (m *deleted) remove() {
	for _, f := range m.all {
		if f.dir {
			m.err = os.RemoveAll(f.path)
		} else {
			m.err = os.Remove(f.path)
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
		// While a directory is deleted, what is open of it can be changed.
		kept = append(kept, e.closeDeleted(f.path, m.dirs)...)
		e.didChangeFiles("delete", f.path, "", f.dir)
	}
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
// of those that stay, as they have changes, if there is to be any such.
func (e *Editor) closeDeleted(path string, keep bool) (kept []string) {
	e.outdateExplorer()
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

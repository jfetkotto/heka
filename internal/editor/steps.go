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

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// fileStep is one of the things that a server wants done to files.
type fileStep struct {
	fileChange
	all bool       // whether a directory is deleted with what is in it
	doc *docChange // what is to be in a file that is made
}

// docChange is what a server changes in a document.
type docChange struct {
	d       *Document
	fresh   bool // whether it is still to be opened
	made    bool // whether a step makes it, which is when it is opened
	version int  // what c is for
	c       edit.ChangeSet
	steps   int // how many there were before the last of the edits
}

// filePlan is what is done to files, one step after the other. Each step is about the files as
// those before it leave them. That can all be looked at before the first one is done, so that
// nothing is done by half.
type filePlan struct {
	e     *Editor
	steps []fileStep
	put   []string // where that is after the steps which they make or move
	lost  []string // the names of what is deleted
}

// before returns where that is now which will be at a path, or what is in it if a step makes it.
// It returns neither if a step takes away what is there.
func (p *filePlan) before(path string) (now string, made *docChange) {
	for _, x := range slices.Backward(p.steps) {
		switch {
		case x.from == "":
			if x.to == path {
				return "", x.doc
			}
		case x.to != "" && within(x.to, path):
			path = x.from + path[len(x.to):]
		case within(x.from, path):
			return "", nil
		}
	}
	return path, nil
}

// after returns where that will be which is at a path now, or "" if it is deleted.
func (p *filePlan) after(path string) string {
	for _, x := range p.steps {
		if x.from == "" || !within(x.from, path) {
			continue
		}
		if x.to == "" {
			return ""
		}
		path = x.to + path[len(x.from):]
	}
	return path
}

// there reports what will be at a path.
func (p *filePlan) there(path string) (found, isDir bool) {
	if p.holds(path) {
		return true, true
	}
	now, made := p.before(path)
	if made != nil || now == "" {
		return made != nil, false
	}
	info, err := os.Lstat(now)
	return err == nil, err == nil && info.IsDir()
}

// holds reports whether the steps put something in a directory, which is made for that if it
// is not there.
func (p *filePlan) holds(dir string) bool {
	return slices.ContainsFunc(p.put, func(path string) bool { return below(dir, path) })
}

// empty reports whether nothing will be left in a directory.
func (p *filePlan) empty(dir string) bool {
	now, _ := p.before(dir)
	in, err := os.ReadDir(now)
	return err == nil && !p.holds(dir) && !slices.ContainsFunc(in, func(f os.DirEntry) bool {
		found, _ := p.there(filepath.Join(dir, f.Name()))
		return found
	})
}

// doc returns the document that will be at a path, or nil if it is not open. It need not have
// a file yet.
func (p *filePlan) doc(path string) *Document {
	now, made := p.before(path)
	if made != nil {
		return made.d
	}
	if now == "" {
		return nil
	}
	d, _ := p.e.docOrPath(now)
	return d
}

// sameFile reports whether a new name is of the file itself, as when only the case of it changes
// and the disk makes no difference there.
func (p *filePlan) sameFile(from, to string) bool {
	a, _ := p.before(from)
	b, _ := p.before(to)
	return sameButCase(a, b)
}

// room returns an error if there can be nothing at a path, for what is above it.
func (p *filePlan) room(path string) error {
	for dir := filepath.Dir(path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		found, isDir := p.there(dir)
		if isDir {
			return nil
		}
		if found {
			now, _ := p.before(dir)
			if info, err := os.Stat(now); err == nil && info.IsDir() {
				return nil // by a link
			}
			return fmt.Errorf("%s is not a directory", nameOf(dir))
		}
	}
	return nil
}

// add has one more thing done, or says why that cannot be.
func (p *filePlan) add(x fileStep) error {
	if err := p.fits(&x); err != nil {
		return err
	}
	p.steps = append(p.steps, x)
	if x.from != "" { // what the steps before have put there goes along
		last := filePlan{steps: []fileStep{x}}
		for i, o := range p.put {
			p.put[i] = last.after(o)
		}
		p.put = slices.DeleteFunc(p.put, func(o string) bool { return o == "" })
	}
	if x.to != "" {
		p.put = append(p.put, x.to)
	}
	return nil
}

// fits returns an error if a step cannot come after those that there are. It also finds out
// what the step is about, and whether something is lost by it.
func (p *filePlan) fits(x *fileStep) error {
	path := cmp.Or(x.from, x.to)
	found, isDir := p.there(path)
	d := p.doc(path)
	x.dir = isDir
	switch {
	case x.from == "" && found:
		return fmt.Errorf("%s exists already", nameOf(path))
	case x.from == "" && d != nil && d != x.doc.d:
		return fmt.Errorf("%s is open", nameOf(path))
	case x.from == "":
	case !found && d == nil:
		return fmt.Errorf("there is no file %s", nameOf(path))
	case x.to != "":
		if below(x.from, x.to) {
			return errors.New("a directory cannot go into itself")
		}
		if there, _ := p.there(x.to); there && !p.sameFile(x.from, x.to) {
			return fmt.Errorf("%s exists already", nameOf(x.to))
		} else if !there && p.doc(x.to) != nil {
			return fmt.Errorf("%s is open", nameOf(x.to))
		}
	case isDir && p.empty(path):
		x.all = false // nothing is lost by it, and nobody has to wait
	case isDir && !x.all:
		return fmt.Errorf("%s is a directory that is not empty", nameOf(path))
	default:
		if now, made := p.before(path); found && made == nil {
			p.lost = append(p.lost, nameOf(now))
		}
	}
	if x.to != "" {
		return p.room(x.to)
	}
	return nil
}

// check returns an error if it can no longer be done: the user can have gone on since it was
// planned.
func (p *filePlan) check() error {
	again := filePlan{e: p.e}
	for _, x := range p.steps {
		if err := again.add(x); err != nil {
			return err
		}
	}
	for _, d := range p.e.docs {
		if d.path != "" && d.Modified() && p.after(d.path) == "" {
			return fmt.Errorf("%s has changes that are not written, and would be deleted", d.Name())
		}
	}
	return nil
}

// told returns what servers hear of the first so many steps: each file by the name that they
// know, and where it ends up. Of one that is made they hear once it is written.
func (p *filePlan) told(steps int) []fileChange {
	all := filePlan{steps: p.steps[:steps]}
	var out []fileChange
	for i, x := range all.steps {
		if x.from == "" {
			continue
		}
		from, made := (&filePlan{steps: all.steps[:i]}).before(x.from)
		if made != nil || slices.ContainsFunc(out, func(c fileChange) bool { return c.from == from }) {
			continue
		}
		if to := all.after(from); to != from {
			out = append(out, fileChange{from: from, to: to, dir: x.dir})
		}
	}
	return out
}

// changeFiles does what is planned, in order, and then calls done with how many steps were. The
// servers are asked first what they want changed along with it, for as long as wait says and not
// at all if that is 0. A directory is deleted on a worker, and what is after it is done later than
// when this returns.
func (e *Editor) changeFiles(p *filePlan, root string, wait time.Duration, done func(steps, changes, changed int, err error)) {
	var changes, changed int
	var askErr error
	if wait > 0 {
		changes, changed, askErr = e.willChangeFiles(wait, p.told(len(p.steps))...)
	}
	var kept []string // what was changed while it was being deleted
	end := func(steps int, err error) {
		e.didChangeFiles(p.told(steps)...)
		e.outdateExplorer()
		if err == nil && len(kept) > 0 {
			err = fmt.Errorf("there are changes that are not written, of what is deleted: %s", strings.Join(kept, ", "))
		}
		done(steps, changes, changed, err)
		if err == nil && askErr != nil {
			e.fail(fmt.Errorf("the files are changed, but what refers to them may not be: %w", askErr))
		}
	}
	later := false
	var from func(i int)
	from = func(i int) {
		for ; i < len(p.steps); i++ {
			x := p.steps[i]
			var err error
			switch {
			case x.from == "":
				err = e.makeStep(x, root)
			case x.to != "":
				err = e.moveStep(x)
			case x.all && x.dir:
				later = true
				var failed error
				e.deleteLater(func() { failed = os.RemoveAll(x.from) }, func() {
					if failed != nil {
						end(i, failed)
						return
					}
					kept = append(kept, e.closeDeleted(x.from, true)...)
					from(i + 1)
				})
				return
			default:
				if err = os.Remove(x.from); err == nil || errors.Is(err, fs.ErrNotExist) {
					kept, err = append(kept, e.closeDeleted(x.from, later)...), nil
				}
			}
			if err != nil {
				end(i, err)
				return
			}
		}
		end(i, nil)
	}
	from(0)
}

// makeStep opens a file that a server makes, without going to it. What is in it is written with
// the rest. Nothing would write one that stays empty, so that is made at once.
func (e *Editor) makeStep(x fileStep, root string) error {
	d, c := x.doc.d, x.doc.c
	if x.doc.made { // or the user has it open
		if err := e.stillFree(x.to); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(x.to), newDirMode); err != nil {
		return err
	}
	e.outdateExplorer()
	if !x.doc.made {
		return nil
	}
	if c.Empty() {
		if err := makeFile(x.to); err != nil {
			return err
		}
		if err := d.read(); err != nil {
			return err
		}
		e.openBehind(d, root)
		e.didChangeFiles(x.fileChange)
		return nil
	}
	e.openBehind(d, root)
	// It is only known by now which line ends the project wants.
	s := d.withEnds(c.Apply(text.Rope{}).String())
	c, err := edit.NewChangeSet(d.text.Len(), edit.Change{Text: s})
	if err == nil {
		e.changeWhole(d, c)
	}
	return err
}

// moveStep gives something the path that a server wants, and makes the directories for it.
func (e *Editor) moveStep(x fileStep) error {
	if !sameButCase(x.from, x.to) {
		if err := e.stillFree(x.to); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(x.to), newDirMode); err != nil {
		return err
	}
	err := os.Rename(x.from, x.to)
	if d, _ := e.docOrPath(x.from); d != nil && errors.Is(err, fs.ErrNotExist) {
		err = nil // it is not written yet
	}
	if err == nil {
		e.movedFile(x.from, x.to)
	}
	return err
}

// stillFree returns an error if something has come to a path since the steps were looked at: the
// user goes on while a directory is deleted, and servers can have changed more.
func (e *Editor) stillFree(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s exists already", nameOf(path))
	}
	if d, _ := e.docOrPath(path); d != nil {
		return fmt.Errorf("%s is open", d.Name())
	}
	return nil
}

// below reports whether a path is of something in a directory.
func below(dir, path string) bool {
	return strings.HasPrefix(path, strings.TrimSuffix(dir, string(filepath.Separator))+string(filepath.Separator))
}

// within reports whether a path is of a directory, or of something in it.
func within(dir, path string) bool { return path == dir || below(dir, path) }

// sameButCase reports whether two paths are of one file, and differ in case.
func sameButCase(a, b string) bool {
	if a == b || !strings.EqualFold(a, b) {
		return false
	}
	x, err := os.Lstat(a)
	y, err2 := os.Lstat(b)
	return err == nil && err2 == nil && os.SameFile(x, y)
}

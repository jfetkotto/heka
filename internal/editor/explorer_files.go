package editor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// fromTop returns a path as the prompts of the explorer have it: from the top of the project.
func (x *explorer) fromTop(path string) string {
	rel, err := filepath.Rel(x.root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return path
	}
	if atHome(rel) {
		return "./" + rel // which is what has that name here
	}
	return rel
}

// typedPath returns the path that was meant by one that was typed in such a prompt. A ~ is the
// home directory there as in :open, but a $ is only that: some frameworks want it in the names
// of files, and the prompt begins with the name that a file has.
func (x *explorer) typedPath(s string) (string, error) {
	if atHome(s) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, s[1:]), nil
	}
	if filepath.IsAbs(s) {
		return filepath.Clean(s), nil
	}
	return filepath.Join(x.root, s), nil
}

// createHere asks for the name of a new file or directory, in the directory of a row.
func createHere(e *Editor, r *fileRow) error {
	x := e.explorer
	dir := r.path
	if !r.Dir {
		dir = filepath.Dir(dir)
	}
	line := ""
	if dir != x.root {
		line = x.fromTop(dir) + string(filepath.Separator)
	}
	e.prompt = &Prompt{Label: "create (with a / at the end a directory):", line: line, at: len(line), done: func(s string) {
		if s == "" || s == line {
			return // no name was given
		}
		path, err := x.typedPath(s)
		if err == nil {
			err = e.createPath(path, strings.HasSuffix(s, string(filepath.Separator)))
		}
		if errors.Is(err, errExists) {
			err = fmt.Errorf("%s exists already", s)
		}
		if _, there := os.Lstat(path); there == nil && !errors.Is(err, errExists) && e.explorer == x && e.side != nil {
			e.reveal(path)
		}
		if err != nil {
			e.fail(err)
			return
		}
		e.say("%s is made", s)
	}}
	return nil
}

// renameHere asks for another path for what is in a row.
func renameHere(e *Editor, r *fileRow) error {
	x := e.explorer
	if err := x.canMove(r); err != nil {
		return err
	}
	line := x.fromTop(r.path)
	e.prompt = &Prompt{Label: "rename to:", line: line, at: len(line), done: func(s string) {
		if s == "" || s == line {
			return
		}
		to, err := x.typedPath(s)
		if err != nil {
			e.fail(err)
			return
		}
		if isDir(to) && !strings.EqualFold(to, r.path) {
			to = filepath.Join(to, r.Name)
		}
		if !isDir(filepath.Dir(to)) {
			e.fail(fmt.Errorf("there is no directory %s", x.fromTop(filepath.Dir(to))))
			return
		}
		err = e.movePath(r.path, to, false)
		if errors.Is(err, errExists) {
			err = fmt.Errorf("%s exists already", x.fromTop(to))
		}
		if _, gone := os.Lstat(to); gone == nil && err == nil && e.explorer == x && e.side != nil {
			e.reveal(to)
		}
		e.fail(err)
	}}
	return nil
}

// canMove returns an error for what is not to be renamed or deleted.
func (x *explorer) canMove(r *fileRow) error {
	if r.gone {
		return errors.New(oneLine(r.Name) + " is deleted already, and only git still has it")
	}
	if r.path == x.root {
		return errors.New("this is the project itself")
	}
	if wd, err := workDir(); err == nil && r.Dir && !r.Link && (wd == r.path || below(r.path, wd)) {
		return errors.New("heka was started in " + oneLine(r.Name))
	}
	return nil
}

// deleteRows asks whether to delete what is selected, and does so.
func (e *Editor) deleteRows() {
	rows, err := e.selectedRows()
	for _, r := range rows {
		if err == nil {
			err = e.explorer.canMove(r)
		}
	}
	if err == nil {
		err = e.unwrittenIn(rows)
	}
	if err != nil {
		e.fail(err)
		return
	}
	e.mode = Normal
	title := "Delete " + oneLine(rows[0].Name)
	if len(rows) > 1 {
		title = fmt.Sprintf("Delete these %d", len(rows))
	}
	dirs, files, all := 0, 0, true
	enough := time.Now().Add(countLimit)
	m := &deleted{}
	for _, r := range rows {
		if err := m.add(r.path, r.Dir && !r.Link); err != nil {
			e.fail(err)
			return
		}
		if r.Dir && !r.Link {
			n, whole := filesIn(r.path, enough)
			dirs, files, all = dirs+1, files+n, all && whole
		}
	}
	if dirs > 0 {
		least := ""
		if !all {
			least = "at least "
		}
		title += " with " + least + number(files, "file", "files") + " in it"
		if len(rows) > 1 {
			title = strings.TrimSuffix(title, "it") + "the directories"
		}
	}
	e.askUser(userQuestion{title: title + "? This cannot be undone", answers: []string{"Leave everything as it is", "Delete"}, done: func(n int) {
		if n != 1 {
			e.say("nothing is deleted")
			return
		}
		if err := e.unwrittenIn(rows); err != nil {
			e.fail(err)
			return
		}
		m.said = oneLine(rows[0].Name) + " is deleted"
		if len(rows) > 1 {
			m.said = fmt.Sprintf("%d deleted", len(rows))
		}
		if err := e.deletePlanned(m); err != nil {
			e.fail(err)
			e.outdateExplorer()
		}
	}})
}

// unwrittenIn returns an error if deleting something would lose changes in the editor.
func (e *Editor) unwrittenIn(rows []*fileRow) error {
	for _, d := range e.docs {
		if d.path != "" && d.Modified() && slices.ContainsFunc(rows, func(r *fileRow) bool { return d.path == r.path || below(r.path, d.path) }) {
			return fmt.Errorf("%s has changes that are not written", d.Name())
		}
	}
	return nil
}

// countLimit is how long to count the files that a question is about.
const countLimit = 200 * time.Millisecond

// filesIn counts the files below a directory, and reports whether those are all.
func filesIn(dir string, enough time.Time) (n int, all bool) {
	all = true
	_ = filepath.WalkDir(dir, func(_ string, f fs.DirEntry, err error) error {
		if err != nil {
			all = false
			return nil
		}
		if !f.IsDir() {
			n++
		}
		if time.Now().After(enough) {
			all = false
			return fs.SkipAll
		}
		return nil
	})
	return n, all
}

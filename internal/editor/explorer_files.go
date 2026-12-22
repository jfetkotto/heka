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
	if rel, err := filepath.Rel(x.root, path); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	return path
}

// typedPath returns the path that was meant by one that was typed in such a prompt.
func (x *explorer) typedPath(s string) string {
	if filepath.IsAbs(s) {
		return filepath.Clean(s)
	}
	return filepath.Join(x.root, s)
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
		path, isDir := x.typedPath(s), strings.HasSuffix(s, string(filepath.Separator))
		if s == "" || s == line {
			return // no name was given
		}
		err := e.createPath(path, isDir)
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
		to := x.typedPath(s)
		if isDir(to) && !strings.EqualFold(to, r.path) {
			to = filepath.Join(to, r.Name)
		}
		if !isDir(filepath.Dir(to)) {
			e.fail(fmt.Errorf("there is no directory %s", x.fromTop(filepath.Dir(to))))
			return
		}
		err := e.movePath(r.path, to, false)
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
	for _, r := range rows {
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
		var names []string
		for _, r := range rows {
			if err := e.deletePath(r.path); err != nil {
				e.fail(err)
				e.outdateExplorer()
				return
			}
			names = append(names, oneLine(r.Name))
		}
		if len(names) == 1 {
			e.say("%s is deleted", names[0])
		} else {
			e.say("%d deleted", len(names))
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

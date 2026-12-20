package editor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/jfetkotto/heka/internal/term"
)

// maxRecent is how many files the list of recent ones has.
const maxRecent = 200

// StartItem is a line of the menu that there is when no file was asked for.
type StartItem struct {
	Key, Label, Detail string
	run                func(*Editor)
}

// startMenu is that menu. It shows in place of an empty document, until there
// is something in that or another is shown.
type startMenu struct {
	doc    *Document
	items  []StartItem
	chosen int
}

// ShowStart shows the start menu, unless there is something else to show.
func (e *Editor) ShowStart() {
	d := e.view.doc
	if d.unsaved > 0 {
		return // it was said that there is something to recover
	}
	command := func(name string) func(*Editor) { return func(e *Editor) { e.run(commands[name]) } }
	m := &startMenu{doc: d}
	add := func(key, label, detail string, run func(*Editor)) {
		m.items = append(m.items, StartItem{key, label, detail, run})
	}
	add("f", "Find a file", "", command("file_picker"))
	if recent := e.recent(1); len(recent) > 0 {
		add("l", "Last file", shorten(recent[0]), func(e *Editor) { e.fail(e.Open(recent[0])) })
		add("r", "Recent files", "", command("recent_files"))
	}
	add("/", "Search the project", "", command("global_search"))
	if len(e.marks) > 0 {
		add("m", "Marks", "", command("mark_picker"))
	}
	add("n", "New file", "", func(e *Editor) { e.start = nil })
	add("t", "Choose a theme", "", func(e *Editor) { e.promptTyped("theme ") })
	if e.options.Tutorial != nil {
		add("T", "Tutorial", "", func(e *Editor) { e.fail(e.openTutorial()) })
	}
	add("?", "All commands", "", command("command_palette"))
	add("q", "Quit", "", func(e *Editor) { e.fail(e.leave(false)) })
	e.start = m
}

// Start returns the start menu and which item is chosen. There are no items if
// it is not showing.
func (e *Editor) Start() (items []StartItem, chosen int) {
	if !e.starting() {
		return nil, 0
	}
	return e.start.items, e.start.chosen
}

func (e *Editor) starting() bool {
	m := e.start
	return m != nil && e.mode != Insert && len(e.views) == 1 && e.view.doc == m.doc &&
		m.doc.path == "" && m.doc.text.Len() == 0 && !m.doc.Modified()
}

// startKey does what a key does in the start menu, and reports whether it does
// anything there. If not it is like any other, so that all commands can be
// used.
func (e *Editor) startKey(k term.KeyEvent) bool {
	m := e.start
	n := len(m.items)
	switch k.String() {
	case "down", "j", "C-n", "tab":
		m.chosen = (m.chosen + 1) % n
	case "up", "k", "C-p", "S-tab":
		m.chosen = (m.chosen + n - 1) % n
	case "ret":
		m.items[m.chosen].run(e)
	case "esc":
		e.start = nil
	default:
		for i, it := range m.items {
			if it.Key == k.Text {
				m.chosen = i
				it.run(e)
				return true
			}
		}
		return false
	}
	return true
}

// recent returns the files that were open last, the latest first, as far as
// they are still there.
func (e *Editor) recent(most int) []string {
	if e.store == nil {
		return nil
	}
	var out []string
	for _, path := range e.store.Recent(maxRecent) {
		if len(out) == most {
			break
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && path != e.view.doc.path {
			out = append(out, path)
		}
	}
	return out
}

// shorten returns a path as it is best read: from the working directory or
// from the home directory.
func shorten(path string) string {
	name := (&Document{path: path}).Name()
	if home, err := os.UserHomeDir(); err == nil && name == path {
		if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
			return filepath.Join("~", rest)
		}
	}
	return name
}

func (e *Editor) pickRecent() {
	paths := e.recent(maxRecent)
	if len(paths) == 0 {
		e.fail(errors.New("there are no recent files"))
		return
	}
	p := &Picker{Title: "Recent files", Paths: true}
	for _, path := range paths {
		p.items = append(p.items, shorten(path))
	}
	p.source = func(item int) (*Document, string) { return e.docOrPath(paths[item]) }
	p.accept = func(item int, as openAs) error { return e.openPath(paths[item], as) }
	e.openPicker(p)
}

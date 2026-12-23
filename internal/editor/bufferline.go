package editor

import (
	"path/filepath"
	"strings"
)

// ShowTabs says when there is a line with the open documents above the views.
type ShowTabs int

const (
	TabsNever ShowTabs = iota
	TabsMultiple
	TabsAlways
)

// Tab is an open document in that line.
type Tab struct {
	Doc    *Document
	Name   string // short, but not the same as that of another file
	Active bool   // it is in the view that keys go to
}

// minTabsHeight is the least there has to be of the screen to spare a row.
const minTabsHeight = 5

// tabRows returns how many rows the line takes: one, or none if it is not
// there.
func (e *Editor) tabRows() int {
	if e.h < minTabsHeight || e.options.Tabs == TabsNever || e.options.Tabs == TabsMultiple && len(e.docs) < 2 {
		return 0
	}
	return 1
}

// Tabs returns what to show in the row above the views, or nothing if there is
// no such row.
func (e *Editor) Tabs() []Tab {
	if e.tabRows() == 0 {
		return nil
	}
	names := shortNames(e.docs)
	var out []Tab
	for i, d := range e.docs {
		out = append(out, Tab{d, names[i], d == e.view.doc})
	}
	return out
}

// shortNames returns the last part of each path, with as many of the
// directories before it as it takes to tell files of one name apart.
func shortNames(docs []*Document) []string {
	names, parts := make([]string, len(docs)), make([]int, len(docs))
	last := func(d *Document, n int) string {
		all := strings.Split(d.path, string(filepath.Separator))
		return strings.Join(all[max(len(all)-n, 0):], string(filepath.Separator))
	}
	for i, d := range docs {
		names[i] = d.Name()
		if d.path != "" {
			parts[i] = 1
			names[i] = last(d, 1)
		}
	}
	for {
		count := map[string]int{}
		for _, n := range names {
			count[n]++
		}
		changed := false
		for i, d := range docs {
			if d.path == "" || count[names[i]] < 2 {
				continue
			}
			parts[i]++
			if n := last(d, parts[i]); n != names[i] {
				names[i], changed = n, true
			}
		}
		if !changed {
			return names
		}
	}
}

// PressTab goes to the document of a tab that was clicked on.
func (e *Editor) PressTab(d *Document) {
	e.inputs++
	e.pressed()
	if e.picker != nil || e.prompt != nil {
		return // as anywhere else, see HandleMouse
	}
	e.dragging = false
	e.leaveKeys()
	if d != e.view.doc {
		e.show(d)
	}
	e.settle()
}

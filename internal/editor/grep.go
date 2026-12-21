package editor

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/picker"
)

// searchDelay is how long to wait for more to be typed before searching.
const searchDelay = 80 * time.Millisecond

// grep searches the files of the project as the regex for it is typed.
func (e *Editor) grep() {
	dir, err := os.Getwd()
	if err != nil {
		e.fail(err)
		return
	}
	dir = picker.Root(dir, e.options.ProjectMarkers)
	p := &Picker{Title: "Search", search: &searching{}}
	var re *regexp.Regexp
	p.source = func(item int) (*Document, string) {
		return e.docOrPath(filepath.Join(dir, p.search.hits[item].Path))
	}
	p.reveal = func(d *Document, item int) edit.Range {
		// The text can have changed since, so it is looked for again.
		t, line := d.text, min(p.search.hits[item].Line, lastLine(d.text))
		start := t.LineStart(line)
		if m := re.FindStringIndex(t.Text(start, t.LineEnd(line))); m != nil {
			return edit.Range{Anchor: start + m[0], Head: start + m[1]}
		}
		return edit.Point(start)
	}
	open := func(item int, as openAs) error {
		if err := e.openPath(filepath.Join(dir, p.search.hits[item].Path), as); err != nil {
			return err
		}
		e.setSelection(e.view, edit.Select(0, p.reveal(e.view.doc, item)))
		e.view.follow(e.cursor(e.view)) // so that aligning has only the rest to do
		e.align(e.view.height / 2)
		return e.registers.write(searchRegister, []string{p.prompt.line}) // for n to go on
	}
	p.accept = func(item int, as openAs) error {
		var err error
		e.jump(func() { err = open(item, as) })
		return err
	}
	p.at = func(item int) (*place, string) {
		h := p.search.hits[item]
		return &place{path: filepath.Join(dir, h.Path), line: h.Line, col: h.Col, size: h.Size, text: h.Raw}, ""
	}
	p.prompt = &Prompt{cancel: e.closePicker, changed: func(line string) {
		p.stop()
		p.note, p.loading, p.search.stale = "", false, true
		p.search.run++
		if line == "" {
			p.search.clear(p)
			return
		}
		var err error
		if re, err = compile(line); err != nil {
			p.search.clear(p)
			p.note = err.Error()
			return
		}
		s := picker.Search{Dir: dir, Pattern: line, IgnoreCase: !hasUpper(line), Instead: map[string]string{}, Exclude: e.options.Exclude, Links: e.options.FollowSymlinks}
		for _, d := range e.docs {
			if rel, err := filepath.Rel(dir, d.path); d.path != "" && d.Modified() && err == nil && filepath.IsLocal(rel) {
				s.Instead[rel] = d.fileText().String()
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		p.cancel, p.loading = cancel, true
		run, send, wait := p.search.run, e.sender(ctx), searchDelay
		if len(e.repeats.playing) > 0 {
			wait = 0
		}
		go func() {
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return
			}
			err := s.Run(ctx, func(hits []picker.Hit) { send(hitsFound{p, run, hits, false, nil}) })
			send(hitsFound{p, run, nil, true, err})
		}()
	}}
	e.openPicker(p)
}

// hasUpper reports whether case matters for a pattern.
func hasUpper(pattern string) bool {
	return strings.IndexFunc(unescaped(pattern), unicode.IsUpper) >= 0
}

// searching is the state of a picker whose items come from a search for what
// is typed, so that all of them fit.
type searching struct {
	run  int // counts the searches, to know the results of an old one
	hits []picker.Hit
	// stale is set while the items are still those of the search before. They
	// stay until there are others, as the list would flicker without them.
	stale bool

	// Of symbols there are these in place of hits, in the order of the server,
	// which knows best what fits.
	ranked  bool
	symbols []lsp.Symbol
	marks   [][2]int // what was typed, in the name of each
}

// place returns the part of an item that was searched for.
func (s *searching) place(item int) (from, to int) {
	if s.ranked {
		return s.marks[item][0], s.marks[item][1]
	}
	return s.hits[item].From, s.hits[item].To
}

func (s *searching) clear(p *Picker) {
	s.hits, s.symbols, s.marks, s.stale = nil, nil, nil, false
	p.items, p.details, p.matches = nil, nil, nil
	p.chosen, p.top = 0, 0
}

type hitsFound struct {
	picker *Picker
	run    int
	hits   []picker.Hit
	done   bool
	err    error
}

func (f hitsFound) apply(e *Editor) {
	p := f.picker
	s := p.search
	if e.picker != p || s.run != f.run {
		return
	}
	if s.stale {
		s.clear(p)
	}
	p.loading = !f.done
	if f.err != nil {
		p.note = f.err.Error()
	}
	s.hits = append(s.hits, f.hits...)
	for _, h := range f.hits {
		p.items = append(p.items, h.Text)
		p.details = append(p.details, fmt.Sprintf("%s:%d", h.Path, h.Line+1))
	}
	p.filter(true)
	e.settlePicker()
}

// order returns the hits by file and line, as they are found in no order.
func (s *searching) order() []int {
	out := make([]int, max(len(s.hits), len(s.symbols)))
	for i := range out {
		out[i] = i
	}
	if s.ranked {
		return out
	}
	slices.SortFunc(out, func(a, b int) int {
		x, y := &s.hits[a], &s.hits[b]
		return cmp.Or(cmp.Compare(x.Path, y.Path), cmp.Compare(x.Line, y.Line))
	})
	return out
}

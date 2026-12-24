package editor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/picker"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/worker"
)

// TodoWords are the words that say in a comment that something is left to do. They count where
// they stand alone and are written as they are here.
type TodoWords []string

// TodoScope goes before a word in the scope that it is drawn with, as each has its own colour.
const TodoScope = "comment.todo."

// todoWord is one of them in a text.
type todoWord struct {
	from, to int
	word     string
}

// in returns those in a text, in their order.
func (w TodoWords) in(s string) (out []todoWord) {
	for _, word := range w {
		for from := 0; word != ""; {
			i := strings.Index(s[from:], word)
			if i < 0 {
				break
			}
			a := from + i
			b := a + len(word)
			from = b
			if a > 0 && isWordByte(word[0]) && isWordByte(s[a-1]) || b < len(s) && isWordByte(word[len(word)-1]) && isWordByte(s[b]) {
				continue // it is a part of another
			}
			out = append(out, todoWord{a, b, word})
		}
	}
	slices.SortFunc(out, func(a, b todoWord) int { return cmp.Compare(a.from, b.from) })
	return out
}

// Mark adds the words that are in comments to what is in a part of a document.
func (w TodoWords) Mark(d *Document, spans []syntax.Span, from, to int) []syntax.Span {
	if len(w) == 0 {
		return spans
	}
	var all, comments []edit.Range
	for _, s := range spans {
		if s.Scope == "comment" || strings.HasPrefix(s.Scope, "comment.") {
			all = append(all, edit.Range{Anchor: s.From, Head: s.To})
		}
	}
	// What is known of the inside of a comment comes after all that is outside.
	slices.SortFunc(all, func(a, b edit.Range) int { return cmp.Compare(a.From(), b.From()) })
	for _, r := range all {
		if n := len(comments); n > 0 && r.From() <= comments[n-1].To() {
			comments[n-1].Head = max(comments[n-1].Head, r.To())
		} else {
			comments = append(comments, r)
		}
	}
	for _, c := range comments {
		// A word can go on outside of what is looked at.
		const more = 64
		start := max(c.From()-more, 0)
		for _, x := range w.in(d.text.Text(start, min(c.To()+more, d.text.Len()))) {
			a, b := max(start+x.from, c.From()), min(start+x.to, c.To())
			if a < b {
				spans = append(spans, syntax.Span{From: a, To: b, Scope: TodoScope + x.word})
			}
		}
	}
	return spans
}

// pattern returns a regex for lines that can have one of them.
func (w TodoWords) pattern() string {
	var out []string
	for _, word := range w {
		s := regexp.QuoteMeta(word)
		if isWordByte(word[0]) {
			s = `\b` + s
		}
		if isWordByte(word[len(word)-1]) {
			s += `\b`
		}
		out = append(out, s)
	}
	return strings.Join(out, "|")
}

// commented returns the first of the words in a line that has something before it that starts a
// comment in the language. To parse each file would take too long.
func (w TodoWords) commented(l *syntax.Language, line string) (todoWord, bool) {
	for _, x := range w.in(line) {
		before := line[:x.from]
		for _, sign := range l.CommentStarts() {
			if i := strings.Index(before, sign); i >= 0 && (sign != "#" || i == 0 || before[i-1] == ' ' || before[i-1] == '\t') {
				return x, true
			}
			// The lines of a block often begin with a star.
			if strings.HasSuffix(sign, "*") && strings.HasPrefix(strings.TrimSpace(before), "*") {
				return x, true
			}
		}
	}
	return todoWord{}, false
}

// todoItem is a line that says that something is left to do.
type todoItem struct {
	hit picker.Hit
	at  *place
}

// pickTodo lists all that is left to do in the project.
func (e *Editor) pickTodo() {
	words := e.options.TodoWords
	if len(words) == 0 {
		e.fail(errors.New("there are no words to look for: todo-words in the settings has them"))
		return
	}
	wd, err := os.Getwd()
	if err != nil {
		e.fail(err)
		return
	}
	dir := picker.Root(wd, e.options.ProjectMarkers)
	ctx, cancel := context.WithCancel(context.Background())
	p := &Picker{Title: "To do", loading: true, cancel: cancel, lasts: true, again: e.pickTodo}
	p.source = func(item int) (*Document, string) {
		if d := p.places[item].doc; d != nil {
			return d, ""
		}
		return e.docOrPath(p.places[item].path)
	}
	p.reveal = func(d *Document, item int) edit.Range { return p.places[item].in(d) }
	p.accept = func(item int, as openAs) error {
		at := *p.places[item]
		return e.splitAnd(as, func() error {
			if at.doc == nil {
				at.path = e.asOpened(at.path)
			}
			var err error
			e.jump(func() { err = e.goTo(&at) })
			return err
		})
	}
	p.at = func(item int) (*place, string) { return p.places[item], "" }
	e.openPicker(p)

	langs := map[string]*syntax.Language{} // by path
	commented := func(h picker.Hit) (todoWord, bool) {
		l, ok := langs[h.Path]
		if !ok {
			l = languageOf(filepath.Join(dir, h.Path))
			langs[h.Path] = l
		}
		if l == nil {
			return todoWord{}, false
		}
		return words.commented(l, h.Raw)
	}
	s := picker.Search{Dir: dir, Pattern: words.pattern(), Instead: e.unwritten(dir), Exclude: e.options.Exclude, Links: e.options.FollowSymlinks}
	// Many projects have such words all over the place, and most are not in comments.
	s.Keep = func(h picker.Hit) bool { _, ok := commented(h); return ok }
	send := e.sender(ctx)
	worker.Go(func() {
		err := s.Run(ctx, func(hits []picker.Hit) { // one call at a time
			var found []todoItem
			for _, h := range hits {
				x, _ := commented(h)
				found = append(found, todoItem{h, &place{path: filepath.Join(dir, h.Path), line: h.Line, col: x.from, size: x.to - x.from, text: picker.Start(h.Raw)}})
			}
			send(todoFound{p, found, false, nil})
		})
		send(todoFound{p, nil, true, err})
	})
}

// languageOf returns the language of a file, by its name or else by its first line.
func languageOf(path string) *syntax.Language {
	if l := syntax.Detect(path, ""); l != nil {
		return l
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	start, _ := io.ReadAll(io.LimitReader(f, 200))
	line, _, _ := strings.Cut(string(start), "\n")
	return syntax.Detect(path, line)
}

type todoFound struct {
	picker *Picker
	items  []todoItem
	done   bool
	err    error
}

func (f todoFound) apply(e *Editor) {
	p := f.picker
	if e.picker != p {
		return
	}
	if f.err != nil {
		p.note = f.err.Error()
	}
	for _, x := range f.items {
		if d, _ := e.docOrPath(x.at.path); d != nil && d.hex == nil {
			x.at.at, x.at.doc = x.at.in(d), d // to move with the text
		}
		p.items = append(p.items, strings.ReplaceAll(strings.TrimSpace(picker.Start(x.hit.Raw[x.at.col:])), "\t", " "))
		p.details = append(p.details, fmt.Sprintf("%s:%d", x.hit.Path, x.hit.Line+1))
		p.places = append(p.places, x.at)
	}
	if f.done {
		p.loading = false
		if len(p.items) == 0 && f.err == nil {
			e.closePicker()
			e.miss("nothing is left to do: no comment has %s", strings.Join(e.options.TodoWords, ", "))
			return
		}
		p.sortByPlace()
	}
	p.filter(true)
	e.settlePicker()
}

// sortByPlace puts what was found in no order in that of the files and lines.
func (p *Picker) sortByPlace() {
	order := make([]int, len(p.items))
	for i := range order {
		order[i] = i
	}
	row := func(i int) (string, int) {
		at := p.places[i]
		return cmp.Or(at.path, p.details[i]), at.row()
	}
	slices.SortFunc(order, func(a, b int) int {
		pathA, lineA := row(a)
		pathB, lineB := row(b)
		return cmp.Or(cmp.Compare(pathA, pathB), cmp.Compare(lineA, lineB))
	})
	items, details, places := make([]string, len(order)), make([]string, len(order)), make([]*place, len(order))
	to := make([]int, len(order))
	for i, was := range order {
		items[i], details[i], places[i], to[was] = p.items[was], p.details[was], p.places[was], i
	}
	p.items, p.details, p.places = items, details, places
	for i, m := range p.matches {
		p.matches[i] = to[m] // so that what is chosen stays that
	}
}

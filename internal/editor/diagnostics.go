package editor

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
)

// Diagnostic is something that a language server found in a document. It stays
// with the text it is about when that moves.
type Diagnostic struct {
	lsp.Diagnostic
	From, To int
	server   *server
	pull     *string      // what it was asked for, or nil if it came by itself
	places   []edit.Range // of what is related, for what is in this document too
}

// Text returns the message in one line, with the server's name for what it is.
func (d Diagnostic) Text() string { return diagnosticText(d.Diagnostic) }

func diagnosticText(d lsp.Diagnostic) string {
	s := strings.Join(strings.Fields(d.Message), " ")
	if d.Code != "" {
		s += " [" + d.Code + "]"
	}
	return s
}

// past is the text of a document as it was told to the servers, and the change
// that was then made to it. What a server says can be of a text from some edits
// ago, and it need not say it again if for the newer one it is the same.
type past struct {
	version int
	text    text.Rope
	change  edit.ChangeSet
}

const maxPast = 200

type published struct {
	s *server
	lsp.Diagnostics
}

func (p published) apply(e *Editor) {
	s := p.s
	if e.servers.running[s.key] != s {
		return
	}
	if len(p.List) == 0 {
		delete(s.diagnostics, p.Path)
	} else {
		s.diagnostics[p.Path] = p.List
	}
	if d, _ := e.docOrPath(p.Path); d != nil && slices.Contains(d.servers, s) && s.ready {
		d.diagnose(s, nil, p.Version, p.List)
	}
}

// sameDiagnostic reports whether two that are in the same place say the same.
func sameDiagnostic(a, b lsp.Diagnostic) bool {
	return a.Severity == b.Severity && a.Code == b.Code && a.Message == b.Message
}

// samePull reports whether two lists of diagnostics are from the same source. Each
// takes the place of what came from there before, and only of that.
func samePull(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b }

// diagnose takes in what a server found in a version of the document, by itself or
// when asked for it.
func (d *Document) diagnose(s *server, pull *string, version *int, list []lsp.Diagnostic) {
	t, since := d.text, []past(nil)
	if version != nil {
		if i := slices.IndexFunc(d.past, func(p past) bool { return p.version == *version }); i >= 0 {
			t, since = d.past[i].text, d.past[i:]
		} else if len(d.past) > 0 && *version < d.past[0].version && len(list) > 0 {
			return // nobody knows any more where that is, and the server is not done with what came after
		}
	}
	d.diagnostics = slices.DeleteFunc(d.diagnostics, func(o Diagnostic) bool { return o.server == s && samePull(o.pull, pull) })
	enc := s.client.Encoding()
	var fresh []Diagnostic
	for _, l := range list {
		o := Diagnostic{Diagnostic: l, From: enc.Offset(t, l.Range.Start), To: enc.Offset(t, l.Range.End), server: s, pull: pull}
		for _, r := range l.Related {
			at := edit.Range{Anchor: -1}
			if r.Path == d.path {
				at = edit.Range{Anchor: enc.Offset(t, r.Range.Start), Head: enc.Offset(t, r.Range.End)}
			}
			o.places = append(o.places, at)
		}
		if o.To <= o.From { // a place, which would not be seen
			o.To = t.NextGrapheme(o.From)
			if line := t.Line(o.From); o.From == t.LineEnd(line) && o.From > t.LineStart(line) {
				o.From, o.To = t.PrevGrapheme(o.From), o.From
			}
		}
		fresh = append(fresh, o)
	}
	for _, p := range since {
		fresh = moved(fresh, p.change)
	}
	// Some servers say by themselves what they also answer, and it is one thing all
	// the same. The newer takes the place of the other.
	at := map[[2]int][]int{} // there can be too many to compare each with each
	for i, n := range fresh {
		at[[2]int{n.From, n.To}] = append(at[[2]int{n.From, n.To}], i)
	}
	d.diagnostics = slices.DeleteFunc(d.diagnostics, func(o Diagnostic) bool {
		return o.server == s && slices.ContainsFunc(at[[2]int{o.From, o.To}], func(i int) bool {
			return sameDiagnostic(fresh[i].Diagnostic, o.Diagnostic)
		})
	})
	d.diagnostics = append(d.diagnostics, fresh...)
	slices.SortStableFunc(d.diagnostics, func(a, b Diagnostic) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.Severity, b.Severity))
	})
}

// moved returns the diagnostics after a change. Those whose text is gone go too.
func moved(list []Diagnostic, c edit.ChangeSet) []Diagnostic {
	out := list[:0]
	for _, o := range list {
		from, to := c.MapPos(o.From, edit.After), c.MapPos(o.To, edit.Before)
		if from >= to && o.From < o.To {
			continue
		}
		o.From, o.To = from, max(from, to)
		for i, p := range o.places {
			if p.Anchor >= 0 {
				o.places[i] = edit.Range{Anchor: c.MapPos(p.Anchor, edit.After), Head: c.MapPos(p.Head, edit.Before)}
			}
		}
		out = append(out, o)
	}
	return out
}

// changeDiagnostics keeps what was found where it is.
func (d *Document) changeDiagnostics(old text.Rope, c edit.ChangeSet) {
	d.diagnostics = moved(d.diagnostics, c)
	if len(d.servers) == 0 {
		return
	}
	if len(d.past) >= maxPast {
		d.past = slices.Delete(d.past, 0, maxPast/2)
	}
	d.past = append(d.past, past{d.version - 1, old, c})
}

// undiagnose forgets what a server found, and all else it said.
func (d *Document) undiagnose(s *server) {
	d.dropUpkeep(s)
	d.diagnostics = slices.DeleteFunc(d.diagnostics, func(o Diagnostic) bool { return o.server == s })
}

// Diagnostics returns what was found in the document, in its order.
func (d *Document) Diagnostics() []Diagnostic { return d.diagnostics }

// DiagnosticHere returns what to say about the cursor: the worst of what it is
// on, or else of its line.
func (e *Editor) DiagnosticHere() (Diagnostic, bool) {
	d := e.view.doc
	if len(d.diagnostics) == 0 || e.mode == Insert {
		return Diagnostic{}, false // it would only be in the way
	}
	at := e.cursor(e.view)
	line := d.text.Line(at)
	start, end := d.text.LineStart(line), d.text.LineEnd(line)
	var best Diagnostic
	found, bestOn := false, false
	for _, o := range d.diagnostics {
		if o.From > end || o.From < start && o.To <= start {
			continue
		}
		on := o.From <= at && at < o.To
		if !found || on && !bestOn || on == bestOn && o.Severity < best.Severity {
			best, found, bestOn = o, true, on
		}
	}
	return best, found
}

// diagnosticsAt returns all that was found at the cursor.
func (e *Editor) diagnosticsAt() (out []Diagnostic) {
	at := e.cursor(e.view)
	for _, o := range e.view.doc.diagnostics {
		if o.From <= at && at < max(o.To, o.From+1) {
			out = append(out, o)
		}
	}
	return out
}

// gotoDiagnostic goes to the next thing that was found, or to the one before.
func (e *Editor) gotoDiagnostic(back bool) {
	list := e.view.doc.diagnostics
	if len(list) == 0 {
		e.nothing("goto_next_diagnostic", "diagnostics", "nothing was found here")
		return
	}
	at, n := e.cursor(e.view), e.times()
	to := -1
	if back {
		for i := len(list) - 1; i >= 0 && n > 0; i-- {
			if list[i].From < at {
				to, at, n = i, list[i].From, n-1
			}
		}
	} else {
		for i := 0; i < len(list) && n > 0; i++ {
			if list[i].From > at {
				to, at, n = i, list[i].From, n-1
			}
		}
	}
	if to < 0 {
		e.miss("there is nothing more that way")
		return
	}
	e.moveToDiagnostic(list[to])
}

// gotoEndDiagnostic goes to the first or last thing that was found.
func (e *Editor) gotoEndDiagnostic(last bool) {
	list := e.view.doc.diagnostics
	if len(list) == 0 {
		e.nothing("goto_first_diagnostic", "diagnostics", "nothing was found here")
		return
	}
	i := 0
	if last {
		i = len(list) - 1
	}
	e.moveToDiagnostic(list[i])
}

func (e *Editor) moveToDiagnostic(o Diagnostic) {
	v := e.view
	e.setSelection(v, edit.Select(0, e.moveTo(v.doc.text, v.sel.Primary(), o.From)))
}

// pickDiagnostic has one of the things found in the document chosen.
func (e *Editor) pickDiagnostic() {
	d := e.view.doc
	list := slices.Clone(d.diagnostics)
	if len(list) == 0 {
		e.nothing("diagnostics_picker", "diagnostics", "nothing was found here")
		return
	}
	p := &Picker{Title: "Errors and warnings in " + d.Name(), again: e.pickDiagnostic}
	for _, o := range list {
		p.items = append(p.items, o.Text())
		p.details = append(p.details, fmt.Sprint(d.text.Line(o.From)+1))
		p.severities = append(p.severities, o.Severity)
		at := edit.Range{Anchor: o.From, Head: o.To}
		p.places = append(p.places, &place{path: d.path, doc: d, at: at, size: at.Len()})
	}
	p.source = func(int) (*Document, string) { return d, "" }
	p.reveal = func(d *Document, item int) edit.Range { return p.places[item].in(d) }
	p.accept = func(item int, as openAs) error {
		return e.splitAnd(as, func() error {
			return e.followPlace(list[item].server, p.places[item].start())
		})
	}
	p.at = func(item int) (*place, string) {
		return p.places[item], list[item].Text()
	}
	e.openPicker(p)
}

// pickWorkspaceDiagnostic has one chosen of all that the servers have found, the
// worst first. They know of files that are not open too.
func (e *Editor) pickWorkspaceDiagnostic() {
	type item struct {
		s    *server
		path string
		lsp.Diagnostic
		at *place // in a document that is open
	}
	var list []item
	add := func(s *server) {
		known := s.known()
		for _, path := range slices.Sorted(maps.Keys(known)) {
			d, _ := e.docOrPath(path)
			if d == nil || !slices.Contains(d.servers, s) {
				for _, l := range known[path] {
					list = append(list, item{s, path, l, nil})
				}
				continue
			}
			for _, o := range d.diagnostics {
				if o.server == s {
					o.Range.Start.Line = d.text.Line(o.From)
					list = append(list, item{s, path, o.Diagnostic, &place{path: path, doc: d, at: edit.Range{Anchor: o.From, Head: o.To}}})
				}
			}
		}
	}
	for _, s := range e.servers.running {
		if s.ready {
			add(s)
		}
	}
	if len(list) == 0 {
		e.nothing("workspace_diagnostics_picker", "diagnostics", "nothing was found in the workspace")
		return
	}
	slices.SortStableFunc(list, func(a, b item) int {
		return cmp.Or(cmp.Compare(a.Severity, b.Severity), cmp.Compare(a.path, b.path), cmp.Compare(a.Range.Start.Line, b.Range.Start.Line))
	})
	p := &Picker{Title: "Errors and warnings in the workspace", again: e.pickWorkspaceDiagnostic}
	for _, it := range list {
		p.items = append(p.items, diagnosticText(it.Diagnostic))
		p.details = append(p.details, fmt.Sprintf("%s:%d", (&Document{path: it.path}).Name(), it.Range.Start.Line+1))
		p.severities = append(p.severities, it.Severity)
		if it.at != nil {
			p.places = append(p.places, it.at)
		}
	}
	p.source = func(i int) (*Document, string) { return e.docOrPath(list[i].path) }
	p.accept = func(i int, as openAs) error {
		it := list[i]
		if it.s.client == nil {
			return it.s.ended()
		}
		return e.splitAnd(as, func() error {
			at := it.at
			if at == nil {
				at = e.finder(it.s).place(lsp.Location{Path: it.path, Range: it.Range})
			} else {
				at = at.start()
			}
			return e.followPlace(it.s, at)
		})
	}
	files := map[*server]*finder{} // it can end while the list is open
	for _, it := range list {
		if files[it.s] == nil {
			files[it.s] = e.finder(it.s)
		}
	}
	p.reveal = func(d *Document, i int) edit.Range {
		it := list[i]
		if it.at != nil {
			return it.at.in(d)
		}
		enc := files[it.s].enc
		return edit.Range{Anchor: enc.Offset(d.text, it.Range.Start), Head: enc.Offset(d.text, it.Range.End)}
	}
	p.at = func(i int) (*place, string) {
		it := list[i]
		if it.at != nil {
			return it.at, p.items[i]
		}
		return files[it.s].place(lsp.Location{Path: it.path, Range: it.Range}), p.items[i]
	}
	e.openPicker(p)
}

package editor

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/state"
	"github.com/jfetkotto/heka/internal/text"
)

// restore gives a document that was just opened what is known about it from
// before: the history, where the cursor was, and changes that were lost.
func (e *Editor) restore(d *Document) {
	if e.store == nil {
		return
	}
	d.found = e.store.Load(d.path)
	lost, last := d.found.Lost, d.found.Last
	if ownState(d.path) {
		last = nil
	}

	// The history of what was lost goes on from the one before it, so if it
	// is newer it is the one to take.
	var base *state.File
	if last != nil && last.Full && e.options.PersistentUndo {
		base = last
	}
	if len(lost) > 0 && lost[0].History.Len() > 0 && (base == nil || lost[0].Time.After(base.Time)) {
		base, lost = lost[0], lost[1:]
		if base.History.Modified() {
			d.unsaved = []unsaved{{step: base.History.At(), in: d.encodingOf(base), from: base}}
		} else {
			e.offerEncoding(d, base)
		}
	}

	disk := d.text
	switch {
	case base != nil:
		was, sel := base.Text, base.Selection
		d.history = base.History
		_, encoded, switches, known := keptEncodings(base)
		d.switches = switches
		if t, ok := d.history.GotoSaved(); ok {
			was, sel = t.Changes.Apply(was), sel.Map(t.Changes)
		}
		// If something else has changed the file, that is one more change
		// to it, and undo goes back through it.
		if c := changeTo(was, disk); !c.Empty() {
			after := sel.Map(c)
			d.history.Record(e.now(), was, c, sel, after)
			sel = after
			if known && !encoded.Same(d.encoding) {
				d.switches = append(d.switches, encodingSwitch{d.history.At(), encoded, d.encoding})
			}
		}
		d.history.MarkSaved()
		d.setLast(sel.Primary().Cursor(disk), base.Row)
	case last != nil:
		line := min(last.Line, disk.Lines()-1)
		at := min(disk.LineStart(line)+last.Column, disk.LineEnd(line))
		// Between characters, if the line is not what it was.
		d.setLast(disk.PrevGrapheme(disk.NextGrapheme(at)), last.Row)
	}
	if !e.options.RestorePosition {
		d.sel, d.top = edit.Selection{}, 0
	}

	// Anything else that was lost becomes a branch of its own, unless it is one already: it is
	// found each time until the user has decided about it. The newest comes last.
	newer := d.unsaved
	d.unsaved = nil
	for _, f := range slices.Backward(lost) {
		c := changeTo(disk, f.Text)
		if c.Empty() {
			e.offerEncoding(d, f)
			continue
		}
		in, step, there := d.encodingOf(f), 0, false
		if base != nil {
			step, there = base.StepOf(f)
		}
		if !there {
			d.history.Record(e.now(), disk, c, d.sel, d.sel.Map(c))
			step = d.history.At()
			if !in.Same(d.encoding) {
				d.switches = append(d.switches, encodingSwitch{step, d.encoding, in})
			}
			d.history.GotoSaved()
		}
		d.unsaved = append(d.unsaved, unsaved{step: step, in: in, from: f})
	}
	slices.Reverse(d.unsaved)
	d.unsaved = append(newer, d.unsaved...)
}

// encodingOf returns what a document was to be written in when it was kept.
func (d *Document) encodingOf(f *state.File) charset.Encoding {
	if enc, _, _, ok := keptEncodings(f); ok {
		return enc
	}
	return d.encoding
}

// offerEncoding has the user recover which encoding a file was to be written in, for what was
// lost with the same text. If that is as it is now there is nothing to recover from it.
func (e *Editor) offerEncoding(d *Document, f *state.File) {
	enc, encoded, _, ok := keptEncodings(f)
	if !ok || enc.Same(encoded) || enc.Same(d.encoding) {
		e.store.Drop(f)
		return
	}
	d.unsaved = append(d.unsaved, unsaved{step: -1, in: enc, from: f})
}

// setLast notes where the cursor was, and puts it there.
func (d *Document) setLast(at, row int) {
	d.last, d.hasLast = edit.Select(0, edit.Point(at)), true
	d.sel, d.top = d.last, max(d.text.Line(at)-row, 0)
}

// changeTo returns the change that makes b of a.
func changeTo(a, b text.Rope) edit.ChangeSet {
	c, err := edit.NewChangeSet(a.Len(), difference(a.String(), b.String())...)
	if err != nil {
		panic(err) // a single change inside a
	}
	return c
}

// ownState reports whether a file is one that git writes anew each time, such as a commit message.
// Where the cursor was in the last one means nothing, nor what was undone in it. The directory that
// git has them in can have any name, as with several work trees of one repository.
func ownState(path string) bool {
	switch filepath.Base(path) {
	case "COMMIT_EDITMSG", "MERGE_MSG", "SQUASH_MSG", "TAG_EDITMSG", "NOTES_EDITMSG", "EDIT_DESCRIPTION", "git-rebase-todo", "addp-hunk-edit.diff":
		return true
	}
	return strings.Contains(path, "/.git/")
}

func (e *Editor) sayFound(d *Document) {
	switch n := len(d.unsaved); {
	case n > 1:
		e.say("unsaved changes from %s were found, and %d older: :recover takes, :recover! drops them", d.unsaved[0].when(), n-1)
	case n == 1:
		e.say("unsaved changes from %s were found: :recover takes, :recover! drops them", d.unsaved[0].when())
	case d.found.Elsewhere:
		e.say("%s is being changed in another heka", d.Name())
	}
	d.told = true
}

func (u unsaved) when() string { return u.from.Time.Format("2 Jan 15:04") }

// RestoreScratch looks for a document without a file that was lost.
func (e *Editor) RestoreScratch() {
	d := e.view.doc
	if e.store == nil || d.path != "" {
		return
	}
	e.restore(d)
	d.found.Elsewhere = false // the others are other documents
	e.setSelection(e.view, d.sel)
	e.sayFound(d)
}

// recover goes to what was lost, the newest first. With drop the user does not want it: then
// what there is of it in the undo tree is all that stays.
func (e *Editor) recover(_ string, drop bool) error {
	d := e.view.doc
	if len(d.unsaved) == 0 {
		return errors.New("there is nothing to recover")
	}
	if drop {
		for _, u := range d.unsaved {
			if !u.foreign {
				e.store.Drop(u.from)
			}
		}
		d.unsaved = nil
		e.say("dropped: only the undo tree still has it")
		return nil
	}
	if d.hex != nil {
		if err := e.showText(d); err != nil {
			return err
		}
	}
	lost := d.unsaved[0]
	d.unsaved = d.unsaved[1:]
	if lost.step >= 0 {
		if t, ok := d.history.Goto(lost.step); ok {
			e.put(t)
			d.detectLineEnding()
		}
	}
	// Not only by the steps, as the user can have chosen another one in between.
	d.encoding = lost.in
	if !lost.foreign {
		d.recovered = append(d.recovered, lost.from) // which goes once this is kept as well
	}
	if d.Modified() {
		e.KeepRecovery()
	} else {
		e.dropRecovered(d)
	}
	said := "recovered: :w writes it, and u goes back"
	if lost.step < 0 {
		said = fmt.Sprintf("recovered: :w writes the file in %s", lost.in)
	}
	if len(d.unsaved) > 0 {
		said += fmt.Sprintf("; :recover goes on to the one from %s", d.unsaved[0].when())
	}
	e.say("%s", said)
	return nil
}

// dropRecovered removes what was recovered, as the user has gone on from there.
func (e *Editor) dropRecovered(d *Document) {
	e.store.Drop(d.recovered...)
	d.recovered = nil
}

// file returns the state of a document.
func (e *Editor) file(d *Document, full bool) *state.File {
	f := e.fileNow(d, full)
	for _, u := range d.unsaved {
		if full && u.step >= 0 {
			f.Has(u.from, u.step)
		}
	}
	return f
}

// selectionIn returns the selection that a document has, or had when it was last in view. After
// a panic in the middle of a change it can still be for the text of before, and then it is the
// start: with one that does not fit, what is kept could not be read.
func (e *Editor) selectionIn(d *Document) edit.Selection {
	sel := d.sel
	if v := e.viewOf(d); v != nil {
		sel = v.sel
	}
	if !sel.Fits(d.text.Len()) {
		return edit.Selection{}
	}
	return sel
}

func (e *Editor) fileNow(d *Document, full bool) *state.File {
	if d.hex != nil {
		return e.hexFile(d, full)
	}
	v, sel := e.viewOf(d), e.selectionIn(d)
	at := sel.Primary().Cursor(d.text)
	line := d.text.Line(at)
	row := line - d.top
	if v != nil {
		row = v.RowOf(line)
	}
	f := &state.File{
		Path: d.path, Time: e.now(),
		Line: line, Column: at - d.text.LineStart(line), Row: max(row, 0),
	}
	if e.options.Folding.Remember {
		f.Folded, f.Folds = true, d.foldsKept()
	}
	if full {
		f.Full, f.Text, f.Selection, f.History = true, d.text, sel, d.history.Snapshot()
		keepEncoding(f, d.encoding, d.encoded, d.switches)
	}
	return f
}

// keepEncoding has a file know the encodings, by the names that they have for the user.
func keepEncoding(f *state.File, enc, encoded charset.Encoding, switches []encodingSwitch) {
	f.Encoding, f.Encoded = enc.String(), encoded.String()
	for _, s := range switches {
		f.Switches = append(f.Switches, state.Switch{Step: s.step, From: s.from.String(), To: s.to.String()})
	}
}

// keptEncodings is the opposite of keepEncoding. Without ok they are not known, as in what
// an older version has kept.
func keptEncodings(f *state.File) (enc, encoded charset.Encoding, switches []encodingSwitch, ok bool) {
	ok = true
	named := func(name string) charset.Encoding {
		enc, err := charset.Named(name)
		ok = ok && err == nil
		return enc
	}
	enc, encoded = named(f.Encoding), named(f.Encoded)
	for _, s := range f.Switches {
		switches = append(switches, encodingSwitch{s.Step, named(s.From), named(s.To)})
	}
	if !ok {
		return 0, 0, nil, false
	}
	return enc, encoded, switches, true
}

// keep keeps the state of a document that was written or is being closed. What was lost and
// not recovered yet stays as it is, for the user to decide about it later.
func (e *Editor) keep(d *Document) {
	if e.store == nil {
		return
	}
	if steps := e.textSteps(d); d.path != "" && !ownState(d.path) && (d.disk.exists || steps > 0) {
		e.store.Save(e.file(d, e.options.PersistentUndo && steps > 0))
	}
	if !d.Modified() {
		e.keepMarks(d)
	}
	e.forget(d)
	e.dropRecovered(d)
}

// textSteps returns how many changes the history of a document has. While it shows bytes that of
// the dump is another one, and none that is kept.
func (e *Editor) textSteps(d *Document) int {
	if d.hex == nil {
		return d.history.Len()
	}
	side, _ := e.synced(d)
	return side.history.Len()
}

func (e *Editor) forget(d *Document) {
	if d.kept != nil {
		e.store.Forget(d.id)
		d.kept = nil
	}
}

// NeedsRecovery reports whether there are changes that would be lost if the
// editor stopped now.
func (e *Editor) NeedsRecovery() bool {
	return e.store != nil && slices.ContainsFunc(e.docs, func(d *Document) bool {
		return d.Modified() && !e.isKept(d) || !d.Modified() && d.kept != nil
	})
}

// isKept reports whether a document can be recovered as it is now, by the name it has now.
func (e *Editor) isKept(d *Document) bool {
	return d.kept != nil && *d.kept == d.toKeep() && !e.store.Failed(d.id)
}

// recoveryFile reads complete bytes without reformatting the dump under
// the cursor. A half-typed byte must not replace a good recovery snapshot.
func (e *Editor) recoveryFile(d *Document) *state.File {
	if d.hex == nil || d.hex.since.Empty() {
		return e.file(d, true)
	}
	h := *d.hex
	regions := h.regions()
	for _, r := range regions {
		if _, err := h.read(r, d.text, true); err != nil {
			if d.kept == nil || d.kept.hexBase != h.base {
				return e.file(d, true) // keep any earlier edits already laid out
			}
			return nil
		}
	}
	h.data, _, _ = h.rebuilt(regions)
	snapshot := *d
	snapshot.hex, snapshot.sel = &h, e.selectionIn(d)
	return e.file(&snapshot, true)
}

// KeepRecovery writes such changes to where they can be recovered from. It reports whether
// there is something to write, which can still fail: then it is to be called again.
func (e *Editor) KeepRecovery() (asked bool) {
	if e.store == nil {
		return false
	}
	for _, d := range e.docs {
		switch {
		case !d.Modified():
			e.forget(d)
		case !e.isKept(d) && d.history.Fits(d.text.Len()):
			// It may not fit if this is the last thing done in a panic. Then
			// what was written before is better.
			f := e.recoveryFile(d)
			if f == nil {
				continue
			}
			e.store.Recovery(d.id, f, d.recovered...)
			now := d.toKeep()
			d.kept, asked = &now, true
		}
	}
	if err := e.store.Err(); err != nil && !e.storeBad {
		e.storeBad = true
		e.fail(errors.New("changes cannot be kept for recovery: " + err.Error()))
	}
	return asked
}

// Close keeps the state of every document, for when the user quits.
func (e *Editor) Close() {
	for _, r := range e.gitRuns {
		r.stop() // the user was told of them
	}
	e.finishGit()
	for e.deleting > 0 { // half of a directory is of no use to anyone
		e.Handle(<-e.messages)
	}
	e.KeepSession()
	for _, d := range e.docs {
		if d != e.view.doc {
			e.keep(d)
		}
	}
	e.keep(e.view.doc) // so that it is the most recent
	e.registers.finish()
}

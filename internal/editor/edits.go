package editor

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

const (
	// formatLimit is how long to wait when asked to lay out a text, and saveLimit
	// when that is only a part of writing it. savesLimit is how long a command that writes
	// files waits in all for a server that does not answer.
	formatLimit = 10 * time.Second
	saveLimit   = 2 * time.Second
	savesLimit  = 2 * saveLimit
)

var (
	errMeanwhile = errors.New("the text has changed meanwhile")
	errNoAnswer  = errors.New("no answer in time")
)

// withEnds gives a text the line ends of the document.
func (d *Document) withEnds(s string) string { return withEnds(s, d.eol) }

func withEnds(s, eol string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if eol == "\r\n" {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	return s
}

// withEndsOf gives a text the line ends that another one has.
func withEndsOf(s, other string) string {
	if strings.Contains(other, "\r\n") {
		return withEnds(s, "\r\n")
	}
	return withEnds(s, "\n")
}

// changeOf returns the edits of a server as one change to the document as it is
// now. They are for an older version of it, or for this one if that is nil.
func (d *Document) changeOf(enc lsp.Encoding, version *int, edits []lsp.TextEdit) (edit.ChangeSet, error) {
	move, old := func(off int, _ edit.Side) int { return off }, d.text
	if version != nil {
		var ok bool
		if move, old, ok = d.since(*version); !ok {
			return edit.ChangeSet{}, errMeanwhile
		}
	}
	return d.changeIn(d.text, old, enc, move, edits)
}

// changeIn returns the edits as one change to a text. They are for an older one, and move says
// where an offset in that is now.
func (d *Document) changeIn(now, old text.Rope, enc lsp.Encoding, move func(int, edit.Side) int, edits []lsp.TextEdit) (edit.ChangeSet, error) {
	all := make([]edit.Change, len(edits)) // of the old text
	for i, x := range edits {
		all[i] = edit.Change{From: enc.Offset(old, x.Range.Start), To: enc.Offset(old, x.Range.End), Text: x.Text}
		if all[i].From > all[i].To {
			return edit.ChangeSet{}, errors.New("a change of the server ends before it starts")
		}
	}
	// They can be listed in any order. It only counts for what is put in at the same place, and
	// what is left of two that touch can be just that.
	slices.SortStableFunc(all, func(a, b edit.Change) int { return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To)) })
	var changes []edit.Change
	for _, x := range all {
		a, b := x.From, x.To
		was := old.Text(a, b)
		from, to := move(a, edit.Before), move(b, edit.After)
		if a == b {
			to = from
		}
		if now.Text(from, to) != was {
			return edit.ChangeSet{}, errMeanwhile
		}
		// Some replace all of the text for a change to one line. What stays as it
		// is keeps its marks and cursors if it is left alone, and so do the characters that the
		// server has others for.
		for _, c := range differenceByLine(lsp.Seen(was), d.withEnds(x.Text)) {
			changes = append(changes, edit.Change{From: from + c.From, To: from + c.To, Text: c.Text})
		}
	}
	return edit.NewChangeSet(now.Len(), changes...)
}

// versions returns the version of each open document by path, for an answer that
// does not say which it is about.
func (e *Editor) versions() map[string]int {
	out := map[string]int{}
	for _, d := range e.docs {
		if d.path != "" {
			out[d.path] = d.version
		}
	}
	return out
}

// applyEdits makes the changes of a server to any number of files, all of them or
// none. Files that are not open get opened, and their text is not written: it can
// all be looked at first, and undone. Renaming and deleting are done at once, as
// the server goes on with the files where they are then. Before anything is
// deleted the user is asked. done is called in the end: files is how many have
// other text now, or how many were moved or deleted if that is all.
func (e *Editor) applyEdits(s *server, asked map[string]int, edits []lsp.FileEdit, done func(changes, files int, err error)) {
	e.applyWithin(formatLimit, s, asked, edits, done)
}

// applyWithin does that, and waits for so long to hear what the servers want changed along with
// files that are moved or deleted. With 0 they are not asked.
func (e *Editor) applyWithin(wait time.Duration, s *server, asked map[string]int, edits []lsp.FileEdit, done func(changes, files int, err error)) {
	fail := func(err error) { done(0, 0, err) }
	if s.client == nil {
		fail(s.ended())
		return
	}
	all, plan, err := e.planEdits(s, asked, edits)
	// check returns an error if it can no longer be done: the user goes on editing until
	// there is a good time for the question.
	check := func() error {
		for _, t := range all {
			now, _ := e.docOrPath(t.d.path)
			if !t.made && (t.fresh && now != nil || !t.fresh && now != t.d || t.d.version != t.version || t.d.hex != nil) {
				return fmt.Errorf("%s: %w", t.d.Name(), errMeanwhile)
			}
		}
		return plan.check()
	}
	if err == nil {
		err = check()
	}
	if err != nil {
		fail(err)
		return
	}
	finish := func() {
		changes, changed := 0, 0
		for _, t := range all {
			for range t.c.Changes() {
				changes++
			}
			if !t.c.Empty() {
				changed++
			}
			if t.made {
				continue
			}
			if t.fresh {
				e.openBehind(t.d, s.key.root)
			}
			if !t.c.Empty() {
				e.changeWhole(t.d, t.c)
			}
		}
		e.changeFiles(plan, s.key.root, wait, func(steps, more, in int, err error) {
			files := changed + in
			if files == 0 {
				files = steps
			}
			if err != nil && files > 0 {
				err = fmt.Errorf("only a part of it is done: %w", err)
			}
			done(changes+more, files, err)
		})
	}
	if len(plan.lost) == 0 {
		finish()
		return
	}
	e.askUser(userQuestion{title: fmt.Sprintf("%s wants to delete %s", s.key.name, strings.Join(plan.lost, ", ")), answers: []string{"Leave everything as it is", "Delete"}, done: func(n int) {
		if n != 1 {
			fail(errors.New("nothing was changed"))
			return
		}
		if err := check(); err != nil {
			fail(err)
			return
		}
		finish()
	}})
}

// planEdits returns the documents that a server changes, with the changes, and what it wants
// done to files. Nothing is done yet, and it is an error if a part of it cannot be.
func (e *Editor) planEdits(s *server, asked map[string]int, edits []lsp.FileEdit) ([]*docChange, *filePlan, error) {
	var all []*docChange
	plan := &filePlan{e: e}
	enc, f := s.client.Encoding(), e.finder(s)
	byPath := map[string]*docChange{}
	open := func(path string) (*docChange, error) {
		if t := byPath[path]; t != nil {
			return t, nil
		}
		t := &docChange{}
		if t.d, _ = e.docOrPath(path); t.d == nil {
			d, err := openDocument(path)
			if err != nil {
				return nil, err
			}
			t.d, t.fresh = d, true
		}
		t.version = t.d.version
		byPath[path] = t
		return t, nil
	}
	// change puts the edits of a file in what there is of it so far.
	change := func(x lsp.FileEdit) error {
		now, t := plan.before(x.Path)
		if t == nil && now != "" {
			now = f.file(now).path
			var err error
			if t, err = open(now); err != nil {
				return err
			}
		}
		if t == nil || t.fresh && !t.made && !t.d.disk.exists {
			return fmt.Errorf("there is no file %s", nameOf(x.Path))
		}
		version := x.Version
		if was, ok := asked[now]; version == nil && ok {
			version = &was
		}
		if t.fresh {
			version = nil
		}
		if t.d.hex != nil || t.fresh && notText(t.d.text) {
			return fmt.Errorf("%s is shown in hex, and cannot be changed as a text", t.d.Name())
		}
		if err := t.add(enc, version, x.Edits, len(plan.steps)); err != nil {
			return fmt.Errorf("%s: %w", t.d.Name(), err)
		}
		if !t.c.Empty() && !slices.Contains(all, t) {
			all = append(all, t)
		}
		return nil
	}
	for _, x := range edits {
		var err error
		found, _ := plan.there(cmp.Or(x.To, x.Path)) // where something is to be, or to go
		switch x.Op {
		case "create":
			if found && x.Overwrite {
				return nil, nil, fmt.Errorf("%s would be lost, which heka does not do for a server", nameOf(x.Path))
			} else if found && x.Ignore {
				continue
			}
			t := &docChange{fresh: true, made: true}
			if d := plan.doc(x.Path); d == nil {
				t.d = emptyDocument(x.Path)
			} else if t, err = open(d.path); err != nil { // the user has it, and has not written it
				return nil, nil, err
			}
			if err = plan.add(fileStep{fileChange: fileChange{to: x.Path}, doc: t}); err == nil && !slices.Contains(all, t) {
				all = append(all, t)
			}
		case "rename":
			if found && !plan.sameFile(x.Path, x.To) {
				if x.Ignore && !x.Overwrite {
					continue
				}
				if x.Overwrite { // the user is asked about that
					err = plan.add(fileStep{fileChange: fileChange{from: x.To}})
				}
			}
			if err == nil {
				err = plan.add(fileStep{fileChange: fileChange{from: x.Path, to: x.To}})
			}
		case "delete":
			if !found && x.Ignore {
				continue
			}
			err = plan.add(fileStep{fileChange: fileChange{from: x.Path}, all: x.Recursive})
		default:
			err = change(x)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	// What is deleted in the end need not change before that.
	all = slices.DeleteFunc(all, func(t *docChange) bool { return !t.made && plan.after(t.d.path) == "" })
	return all, plan, nil
}

// add puts in more edits. They are for the text at the version, or for what the ones before them
// make of it if there have been steps since.
func (t *docChange) add(enc lsp.Encoding, version *int, edits []lsp.TextEdit, steps int) error {
	if t.c.Empty() {
		c, err := t.d.changeOf(enc, version, edits)
		t.c, t.steps = c, steps
		return err
	}
	if t.steps == steps {
		return errors.New("there are changes to it by two names")
	}
	if version != nil && *version != t.version {
		return errMeanwhile
	}
	now := t.c.Apply(t.d.text)
	c, err := t.d.changeIn(now, now, enc, func(off int, _ edit.Side) int { return off }, edits)
	if err == nil {
		t.c, t.steps = t.c.Compose(c), steps
	}
	return err
}

// sayEdits tells what was done, and what is left to do if it is not all in sight.
func (e *Editor) sayEdits(what string, changes, files int) {
	switch {
	case files == 0:
		e.say("%s: there is nothing to change", what)
	case changes == 0:
		e.say("%s: done", what)
	case files == 1:
		e.say("%s: %d change(s)", what, changes)
	default:
		e.say("%s: %d changes in %d files, which :wa writes", what, changes, files)
	}
}

// editAnswer reads a workspace edit, and makes it. then is what to do after that, or nil. It
// is not done if the user is asked and does not want the edit.
func (e *Editor) editAnswer(what string, data json.RawMessage, asked map[string]int, then func()) func(s *server) (func(*Editor), error) {
	return func(s *server) (func(*Editor), error) {
		files, err := lsp.ParseWorkspaceEdit(data)
		if err != nil {
			return nil, err
		}
		return func(e *Editor) {
			e.applyEdits(s, asked, files, func(changes, changed int, err error) {
				if err != nil {
					e.fail(err)
					return
				}
				e.sayEdits(what, changes, changed)
				if then != nil {
					then()
				}
			})
		}, nil
	}
}

// renameSymbol asks for another name for what is at the cursor.
func (e *Editor) renameSymbol() {
	const what = "renaming"
	s, err := e.serverFor("rename", what)
	if err != nil {
		e.fail(err)
		return
	}
	t, at := e.view.doc.text, e.cursor(e.view) // also for the answer, which is about this text
	if !s.client.Prepares("renameProvider") {
		from, to := nameAt(t, at)
		if from == to {
			e.miss("there is no name here")
			return
		}
		e.promptRename(t.Text(from, to))
		return
	}
	e.ask(question{method: "prepareRename", provider: "rename", what: what, read: func(s *server, answer json.RawMessage) (func(*Editor), error) {
		can, err := lsp.ParseRenameable(answer)
		if err != nil {
			return nil, err
		}
		return func(e *Editor) {
			if can == nil {
				e.miss("this cannot have another name")
				return
			}
			name := can.Name
			if name == "" {
				from, to := nameAt(t, at)
				if can.Range != nil {
					enc := s.client.Encoding()
					from, to = enc.Offset(t, can.Range.Start), enc.Offset(t, can.Range.End)
				}
				name = t.Text(min(from, to), max(from, to))
			}
			e.promptRename(name)
		}, nil
	}})
}

// promptRename has the name changed, which is there to begin with.
func (e *Editor) promptRename(name string) {
	e.prompt = &Prompt{Label: "rename to:", line: name, at: len(name), done: func(to string) {
		if to == "" || to == name {
			e.say("the name stays as it is")
			return
		}
		asked := e.versions()
		e.ask(question{method: "rename", what: "renaming", params: map[string]any{"newName": to}, read: func(s *server, answer json.RawMessage) (func(*Editor), error) {
			return e.editAnswer(fmt.Sprintf("%s is now %s", name, to), answer, asked, nil)(s)
		}})
	}}
}

// nameAt returns the word that an offset is in or right after.
func nameAt(t text.Rope, at int) (from, to int) {
	line := t.Line(at)
	start, end := t.LineStart(line), t.LineEnd(line)
	at = min(at, end)
	before, after := t.Text(start, at), t.Text(at, end)
	rest := strings.TrimLeftFunc(after, func(c rune) bool { return classify(c) == wordChar })
	return start + wordBefore(before), at + len(after) - len(rest)
}

// pickAction has one chosen of what a server can do about what is selected, or
// about what it found in the line.
func (e *Editor) pickAction() {
	const provider = "codeAction"
	s, err := e.serverFor(provider, "actions")
	if err != nil {
		e.fail(err)
		return
	}
	d, enc := e.view.doc, s.client.Encoding()
	r := e.view.sel.Primary()
	from, to := r.From(), r.To()
	if d.text.NextGrapheme(from) >= to {
		from = e.cursor(e.view) // it is only the cursor
		to = from
	}
	lineStart, lineEnd := d.text.LineStart(d.text.Line(from)), d.text.LineEnd(d.text.Line(to))
	found := []json.RawMessage{}
	for _, o := range d.diagnostics {
		if o.server == s && o.From <= lineEnd && o.To >= lineStart {
			found = append(found, o.now(enc, d.text))
		}
	}
	// The message at the bottom can be about something else in the line, and that
	// is then what one wants to be rid of.
	places := []lsp.Range{{Start: enc.Position(d.text, from), End: enc.Position(d.text, to)}}
	if o, ok := e.DiagnosticHere(); ok && o.server == s && from == to && !(o.From <= from && from < o.To) {
		at := enc.Position(d.text, o.From)
		places = append(places, lsp.Range{Start: at, End: at})
	}
	e.askActions(s, d, places, found, nil)
}

// askActions asks what can be done at each place, one after the other, and then
// has one chosen of all that.
func (e *Editor) askActions(s *server, d *Document, places []lsp.Range, found []json.RawMessage, actions []lsp.Action) {
	asked := e.versions()
	e.request(s, "textDocument/codeAction", map[string]any{
		"textDocument": map[string]any{"uri": d.uri},
		"range":        places[0],
		"context":      map[string]any{"diagnostics": found, "triggerKind": 1},
	}, func(s *server, answer json.RawMessage) (func(*Editor), error) {
		more, err := lsp.ParseActions(answer)
		if err != nil {
			return nil, err
		}
		for _, a := range more {
			if !slices.ContainsFunc(actions, func(o lsp.Action) bool { return o.Title == a.Title && o.Kind == a.Kind }) {
				actions = append(actions, a)
			}
		}
		return func(e *Editor) {
			switch {
			case len(places) > 1 && s.client != nil:
				e.askActions(s, d, places[1:], found, actions)
			case len(actions) == 0:
				e.miss("there is nothing that %s can do here", s.key.name)
			default:
				e.chooseAction(s, actions, asked)
			}
		}, nil
	})
}

func (e *Editor) chooseAction(s *server, actions []lsp.Action, asked map[string]int) {
	slices.SortStableFunc(actions, func(a, b lsp.Action) int { return actionRank(a) - actionRank(b) })
	p := &Picker{Title: "Fixes and code actions"}
	for _, a := range actions {
		p.items = append(p.items, a.Title)
		p.details = append(p.details, a.Kind)
	}
	p.accept = func(item int, _ openAs) error {
		e.act(s, actions[item], asked)
		return nil
	}
	e.openPicker(p)
}

// actionRank puts what mends something before what only changes it.
func actionRank(a lsp.Action) int {
	switch {
	case a.Preferred:
		return 0
	case strings.HasPrefix(a.Kind, "quickfix"):
		return 1
	case strings.HasPrefix(a.Kind, "refactor"):
		return 2
	}
	return 3
}

// now returns the diagnostic as the server has it, but where it is by now.
func (d Diagnostic) now(enc lsp.Encoding, t text.Rope) json.RawMessage {
	all := map[string]any{}
	if json.Unmarshal(d.Raw, &all) != nil {
		return d.Raw
	}
	all["range"] = lsp.Range{Start: enc.Position(t, d.From), End: enc.Position(t, d.To)}
	out, err := json.Marshal(all)
	if err != nil {
		return d.Raw
	}
	return out
}

// act does what was chosen. The server can have left out the changes until now.
func (e *Editor) act(s *server, a lsp.Action, asked map[string]int) {
	if s.client == nil {
		e.fail(s.ended())
		return
	}
	if a.Edit == nil && a.Command == nil && s.client.Resolves("codeActionProvider") {
		e.request(s, "codeAction/resolve", a.Raw, func(s *server, answer json.RawMessage) (func(*Editor), error) {
			full, err := lsp.ParseAction(answer)
			if err != nil {
				return nil, err
			}
			return func(e *Editor) { e.doAction(s, full, asked) }, nil
		})
		return
	}
	e.doAction(s, a, asked)
}

func (e *Editor) doAction(s *server, a lsp.Action, asked map[string]int) {
	if a.Edit == nil && a.Command != nil {
		e.runCommand(s, a.Title, a.Command)
		return
	}
	var then func()
	if a.Command != nil {
		then = func() {
			if s.client != nil { // it can have ended while the user was asked
				e.runCommand(s, a.Title, a.Command)
			}
		}
	}
	do, err := e.editAnswer(a.Title, a.Edit, asked, then)(s)
	if err != nil {
		e.fail(err)
		return
	}
	do(e)
}

// runCommand has a server do something that it offered. what is for the message
// when it is done, or "" for none.
func (e *Editor) runCommand(s *server, what string, c *lsp.Command) {
	run := &runningCommand{e.versions()}
	s.commands = append(s.commands, run)
	gone := s.gone
	messages := e.messages
	s.client.Call(context.Background(), "workspace/executeCommand", c, func(_ json.RawMessage, err error) {
		select {
		case messages <- commandDone{s, run, what, serverError(s, err)}:
		case <-gone:
		}
	})
}

// commandDone is sent when a server has done what it was told to.
type commandDone struct {
	s    *server
	run  *runningCommand
	what string
	err  error
}

func (c commandDone) apply(e *Editor) {
	c.s.commands = slices.DeleteFunc(c.s.commands, func(o *runningCommand) bool { return o == c.run })
	if c.err != nil {
		e.fail(c.err)
	} else if e.status == "" && c.what != "" {
		e.say("%s: done", c.what)
	}
}

// wantsEdit is a server that wants to change files, as a part of a command.
type wantsEdit struct {
	s     *server
	edit  json.RawMessage
	reply func(error)
}

func (w wantsEdit) apply(e *Editor) {
	if len(w.s.commands) == 0 {
		w.reply(errors.New("nobody asked for it"))
		return
	}
	files, err := lsp.ParseWorkspaceEdit(w.edit)
	if err != nil {
		w.reply(err)
		e.fail(err)
		return
	}
	// It may not answer anything before it has the reply to this. Of several commands it is at the
	// oldest, as most servers do one thing after the other.
	e.applyWithin(saveLimit, w.s, w.s.commands[0].knows, files, func(changes, changed int, err error) {
		w.reply(err)
		for _, c := range w.s.commands {
			c.knows = e.versions()
		}
		if err != nil {
			e.fail(err)
		} else {
			e.sayEdits(w.s.key.name, changes, changed)
		}
	})
	e.settle()
}

// waitFor asks a server something and waits for the answer. What else comes in
// meanwhile is seen to, as the answer is behind it.
func (e *Editor) waitFor(s *server, method string, params any, limit time.Duration) (json.RawMessage, error) {
	type reply struct {
		data json.RawMessage
		err  error
	}
	if e.saving != nil {
		if limit = min(limit, savesLimit-e.saving[s]); limit <= 0 {
			return nil, serverError(s, errNoAnswer)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	done := make(chan reply, 1)
	s.client.Call(ctx, method, params, func(data json.RawMessage, err error) { done <- reply{data, err} })
	for {
		select {
		case r := <-done:
			if ctx.Err() == nil {
				return r.data, serverError(s, r.err)
			}
		case m := <-e.messages:
			e.Handle(m)
			continue
		case <-ctx.Done():
		}
		if e.saving != nil {
			e.saving[s] += limit
		}
		return nil, serverError(s, errNoAnswer)
	}
}

// startSaving is for a command that writes files, and returns what to call at its end. A server that
// does not answer is only waited for so long in all then, and not for each of the files.
func (e *Editor) startSaving() (end func()) {
	if e.saving != nil {
		return func() {} // it is a part of one that does
	}
	e.saving = map[*server]time.Duration{}
	return func() { e.saving = nil }
}

// meanwhile runs f on a worker and waits for it. What comes in until then is seen to, so that
// nothing else has to wait for this one.
func (e *Editor) meanwhile(f func()) {
	done := make(chan struct{})
	worker.Go(func() {
		defer close(done)
		f()
	})
	for {
		select {
		case <-done:
			return
		case m := <-e.messages:
			e.Handle(m)
		}
	}
}

// formatForSave does what is to be done to a text before it is written. That
// there is no server for it is no error: many files are edited without one.
func (e *Editor) formatForSave(d *Document) error {
	l := e.options.Languages[d.Language()]
	var first error
	if n := len(d.Conflicts()); n > 0 { // which no formatter can read
		if l.OrganiseImports && d.hasServer() || l.FormatOnSave && (len(l.Formatter) > 0 || d.hasServer()) {
			return fmt.Errorf("it has %s", countedConflicts(n))
		}
		return nil
	}
	if l.OrganiseImports && d.hasServer() {
		first = e.organiseImports(d, saveLimit)
	}
	if l.FormatOnSave && (len(l.Formatter) > 0 || d.hasServer()) {
		if err := e.format(d, saveLimit); first == nil {
			first = err
		}
	}
	return first
}

func (d *Document) hasServer() bool {
	return slices.ContainsFunc(d.servers, func(s *server) bool { return s.client != nil })
}

func (e *Editor) butNotFormatted() string {
	if e.notFormatted == nil {
		return ""
	}
	return fmt.Sprintf(", but not formatted: %v", e.notFormatted)
}

// provider returns a server of a document that can do something.
func (d *Document) provider(name string) (*server, error) {
	var starting error // which is only of interest if no other can do it
	for _, s := range d.servers {
		switch {
		case s.client == nil:
		case !s.ready:
			starting = cmp.Or(starting, fmt.Errorf("%s is still starting", s.key.name))
		case s.client.Provides(name):
			return s, nil
		}
	}
	return nil, starting
}

// format lays out a document, with a program if there is one in the settings, or
// else with the language server.
func (e *Editor) format(d *Document, limit time.Duration) error {
	if d.hex != nil {
		return errInHex
	}
	c, err := e.formatted(d, limit)
	if err == nil && !c.Empty() {
		e.changeWhole(d, c)
	}
	return err
}

// formatted returns the change that lays out a document.
func (e *Editor) formatted(d *Document, limit time.Duration) (edit.ChangeSet, error) {
	if program := e.options.Languages[d.Language()].Formatter; len(program) > 0 {
		version, path, t := d.version, d.path, d.text
		var out string
		var err error
		e.meanwhile(func() { out, err = runFormatter(program, path, t.String(), limit) })
		if err != nil {
			return edit.ChangeSet{}, fmt.Errorf("%s: %w", filepath.Base(program[0]), err)
		}
		if d.version != version {
			return edit.ChangeSet{}, errMeanwhile
		}
		return edit.NewChangeSet(d.text.Len(), differenceByLine(d.text.String(), d.withEnds(out))...)
	}
	s, err := d.provider("documentFormattingProvider")
	if err != nil {
		return edit.ChangeSet{}, err
	}
	if s == nil {
		return edit.ChangeSet{}, errors.New("there is nothing to format this with: :languages-open has a formatter for each language")
	}
	return e.askFormat(s, d, "formatting", []map[string]any{{}}, limit)
}

// formatOptions says how a document is to be indented, as servers want to know.
func (d *Document) formatOptions() map[string]any {
	return map[string]any{"tabSize": d.IndentWidth(), "insertSpaces": d.indent != "\t"}
}

// askFormat asks a server to lay out parts of a document, all of them as they are
// now, and returns that as one change.
func (e *Editor) askFormat(s *server, d *Document, method string, parts []map[string]any, limit time.Duration) (edit.ChangeSet, error) {
	enc, version := s.client.Encoding(), d.version
	var all []lsp.TextEdit
	for _, params := range parts {
		if s.client == nil {
			return edit.ChangeSet{}, s.ended()
		}
		params["textDocument"], params["options"] = map[string]any{"uri": d.uri}, d.formatOptions()
		answer, err := e.waitFor(s, "textDocument/"+method, params, limit)
		if err != nil {
			return edit.ChangeSet{}, err
		}
		edits, err := lsp.ParseTextEdits(answer)
		if err != nil {
			return edit.ChangeSet{}, serverError(s, err)
		}
		for _, x := range edits {
			if len(parts) == 1 || !slices.Contains(all, x) { // two parts can need the same
				all = append(all, x)
			}
		}
	}
	c, err := d.changeOf(enc, &version, all)
	if err != nil {
		return c, serverError(s, err)
	}
	return c, nil
}

// formatSelections lays out the lines that are selected. Where only whole texts
// can be laid out, what would change in other lines is left as it is.
func (e *Editor) formatSelections() {
	d := e.view.doc
	var lines [][2]int // the first and the last
	for _, r := range e.view.sel.Ranges() {
		a, b := d.text.Line(r.From()), d.text.Line(max(r.From(), d.text.PrevGrapheme(r.To())))
		if n := len(lines); n > 0 && a <= lines[n-1][1]+1 {
			lines[n-1][1] = max(b, lines[n-1][1])
			continue
		}
		lines = append(lines, [2]int{a, b})
	}
	c, err := e.formattedLines(d, lines)
	switch {
	case err != nil:
		e.fail(err)
	case c.Empty():
		e.say("there is nothing to lay out in another way")
	default:
		e.changeWhole(d, c)
	}
}

func (e *Editor) formattedLines(d *Document, lines [][2]int) (edit.ChangeSet, error) {
	if len(e.options.Languages[d.Language()].Formatter) == 0 {
		s, err := d.provider("documentRangeFormattingProvider")
		if err != nil {
			return edit.ChangeSet{}, err
		}
		if s != nil {
			var parts []map[string]any
			enc := s.client.Encoding()
			for _, l := range lines {
				parts = append(parts, map[string]any{"range": lsp.Range{
					Start: enc.Position(d.text, d.text.LineStart(l[0])), End: enc.Position(d.text, d.text.LineEnd(l[1])),
				}})
			}
			return e.askFormat(s, d, "rangeFormatting", parts, formatLimit)
		}
	}
	version := d.version
	whole, err := e.formatted(d, formatLimit)
	if err != nil {
		return whole, err
	}
	if d.version != version {
		return edit.ChangeSet{}, errMeanwhile
	}
	var kept []edit.Change
	for c := range whole.Changes() {
		a, b := d.text.Line(c.From), d.text.Line(max(c.From, c.To-1))
		if slices.ContainsFunc(lines, func(l [2]int) bool { return a <= l[1] && b >= l[0] }) {
			kept = append(kept, c)
		}
	}
	return edit.NewChangeSet(d.text.Len(), kept...)
}

// organiseImports has the server see to the imports of a document.
func (e *Editor) organiseImports(d *Document, limit time.Duration) error {
	const kind = "source.organizeImports"
	s, err := d.provider("codeActionProvider")
	if err != nil {
		return err
	}
	if s == nil {
		return errors.New("there is no language server for this that knows about imports")
	}
	enc, asked := s.client.Encoding(), e.versions()
	answer, err := e.waitFor(s, "textDocument/codeAction", map[string]any{
		"textDocument": map[string]any{"uri": d.uri},
		"range":        lsp.Range{End: enc.Position(d.text, d.text.Len())},
		"context":      map[string]any{"diagnostics": []any{}, "only": []string{kind}},
	}, limit)
	if err != nil {
		return err
	}
	actions, err := lsp.ParseActions(answer)
	if err != nil {
		return serverError(s, err)
	}
	i := slices.IndexFunc(actions, func(a lsp.Action) bool { return strings.HasPrefix(a.Kind, kind) })
	if i < 0 {
		return nil // they are as they should be
	}
	a := actions[i]
	if a.Edit == nil && a.Command == nil && s.client != nil && s.client.Resolves("codeActionProvider") {
		if answer, err = e.waitFor(s, "codeAction/resolve", a.Raw, limit); err != nil {
			return err
		}
		if a, err = lsp.ParseAction(answer); err != nil {
			return serverError(s, err)
		}
	}
	files, err := lsp.ParseWorkspaceEdit(a.Edit)
	if err == nil && slices.ContainsFunc(files, func(f lsp.FileEdit) bool { return f.Op != "" }) {
		err = errors.New("it is not only imports that would change")
	}
	if err == nil && a.Edit != nil {
		e.applyEdits(s, asked, files, func(_, _ int, e error) { err = e })
	}
	if err == nil && a.Command != nil {
		err = e.commandFor(s, a.Command, limit) // some servers send all that they change from there
	}
	return err
}

// commandFor has a server do something that it offered, and waits until it has, with what it wants
// changed for that.
func (e *Editor) commandFor(s *server, c *lsp.Command, limit time.Duration) error {
	if s.client == nil {
		return s.ended()
	}
	run := &runningCommand{e.versions()}
	s.commands = append(s.commands, run)
	_, err := e.waitFor(s, "workspace/executeCommand", c, limit)
	s.commands = slices.DeleteFunc(s.commands, func(o *runningCommand) bool { return o == run })
	return err
}

// runFormatter gives the text to a program, and returns what it makes of it.
func runFormatter(program []string, path, text string, limit time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, program[0], program[1:]...)
	cmd.WaitDelay = 100 * time.Millisecond
	if dir := filepath.Dir(path); path != "" {
		if _, err := os.Stat(dir); err == nil {
			cmd.Dir = dir // for it to find its settings
		}
	}
	var out, said bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(text), &out, &said
	err := runWhole(ctx, cmd)
	if ctx.Err() != nil {
		return "", errNoAnswer
	}
	if err != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(said.String()), "\n"); line != "" {
			return "", errors.New(line)
		}
		return "", err
	}
	if out.Len() == 0 && strings.TrimSpace(text) != "" {
		return "", errors.New("it gave nothing back")
	}
	return out.String(), nil
}

// readFile puts the text of a file in below the lines of each selection, and selects it,
// as pasting lines does. Of a file that is open it is what is there, written or not. With a
// ! it is what a command writes.
func (e *Editor) readFile(arg string, _ bool) error {
	if line, ok := strings.CutPrefix(arg, "!"); ok {
		return e.readCommand(line)
	}
	if arg == "" {
		return errors.New("which file? Or :read !date for what a command writes")
	}
	if err := e.canChange(); err != nil {
		return err
	}
	path, err := expandPath(arg)
	if err != nil {
		return err
	}
	if path, err = filepath.Abs(path); err != nil {
		return err
	}
	var s string
	if o, _ := e.docOrPath(e.asOpened(path)); o != nil && o.hex == nil {
		s = o.text.String()
	} else {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a file", arg)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		s, _ = charset.Decode(string(data))
	}
	if notText(text.New(s)) {
		return fmt.Errorf("%s is not text", arg)
	}
	e.putBelow(s, arg)
	return nil
}

// putBelow puts text in below the lines of each selection, and selects it.
func (e *Editor) putBelow(s, from string) {
	if s == "" {
		e.say("%s gave nothing", from)
		return
	}
	d := e.view.doc
	s = d.withEnds(s)
	if !endsLine(s) {
		s += d.eol
	}
	e.count = 0
	e.paste([]string{s}, pasteAfter)
	e.say("%s from %s", number(strings.Count(s, "\n"), "line", "lines"), from)
}

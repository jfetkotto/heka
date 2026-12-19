package editor

import (
	"bytes"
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

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
)

const (
	// formatLimit is how long to wait when asked to lay out a text, and saveLimit
	// when that is only a part of writing it.
	formatLimit = 10 * time.Second
	saveLimit   = 2 * time.Second
)

var (
	errMeanwhile = errors.New("the text has changed meanwhile")
	errNoAnswer  = errors.New("no answer in time")
)

// withEnds gives a text the line ends of the document.
func (d *Document) withEnds(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if d.eol == "\r\n" {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	return s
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
	var changes []edit.Change
	for _, x := range edits {
		a, b := enc.Offset(old, x.Range.Start), enc.Offset(old, x.Range.End)
		was := old.Text(a, b)
		from, to := move(a, edit.Before), move(b, edit.After)
		if a == b {
			to = from
		}
		if d.text.Text(from, to) != was {
			return edit.ChangeSet{}, errMeanwhile
		}
		// Some replace all of the text for a change to one line. What stays as it
		// is keeps its marks and cursors if it is left alone.
		for _, c := range differenceByLine(was, d.withEnds(x.Text)) {
			changes = append(changes, edit.Change{From: from + c.From, To: from + c.To, Text: c.Text})
		}
	}
	return edit.NewChangeSet(d.text.Len(), changes...)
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
// none. Files that are not open get opened, and nothing is written: it can all be
// looked at first, and undone.
func (e *Editor) applyEdits(s *server, asked map[string]int, files []lsp.FileEdit) (changes, changed int, err error) {
	if s.client == nil {
		return 0, 0, fmt.Errorf("%s has ended", s.key.name)
	}
	type todo struct {
		d     *Document
		fresh bool
		c     edit.ChangeSet
	}
	var all []todo
	enc, f := s.client.Encoding(), e.finder(s)
	for _, x := range files {
		path := f.file(x.Path).path
		t := todo{}
		if t.d, _ = e.docOrPath(path); t.d == nil {
			if t.d, err = openDocument(path); err != nil {
				return 0, 0, err
			}
			t.fresh = true
		}
		if x.Create == (t.d.disk.exists || !t.fresh) {
			if x.Create {
				return 0, 0, fmt.Errorf("%s exists already", t.d.Name())
			}
			if t.fresh {
				return 0, 0, fmt.Errorf("there is no file %s", t.d.Name())
			}
		}
		version := x.Version
		if was, ok := asked[path]; version == nil && ok {
			version = &was
		}
		if t.fresh {
			version = nil
		}
		if t.c, err = t.d.changeOf(enc, version, x.Edits); err != nil {
			return 0, 0, fmt.Errorf("%s: %w", t.d.Name(), err)
		}
		if t.c.Empty() && !x.Create {
			continue
		}
		all = append(all, t)
	}
	for _, t := range all {
		if t.fresh {
			e.openBehind(t.d, s.key.root)
		}
		if !t.c.Empty() {
			e.changeWhole(t.d, t.c)
		}
		for range t.c.Changes() {
			changes++
		}
	}
	return changes, len(all), nil
}

// sayEdits tells what was done, and what is left to do if it is not all in sight.
func (e *Editor) sayEdits(what string, changes, files int) {
	switch {
	case files == 0:
		e.say("%s: there is nothing to change", what)
	case files == 1:
		e.say("%s: %d change(s)", what, changes)
	default:
		e.say("%s: %d changes in %d files, which :wa writes", what, changes, files)
	}
}

// editAnswer reads a workspace edit, and makes it.
func (e *Editor) editAnswer(what string, data json.RawMessage, asked map[string]int) func(s *server) (func(*Editor), error) {
	return func(s *server) (func(*Editor), error) {
		files, err := lsp.ParseWorkspaceEdit(data)
		if err != nil {
			return nil, err
		}
		return func(e *Editor) {
			changes, changed, err := e.applyEdits(s, asked, files)
			if err != nil {
				e.fail(err)
				return
			}
			e.sayEdits(what, changes, changed)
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
	d, at := e.view.doc, e.cursor(e.view)
	if !s.client.Prepares("renameProvider") {
		from, to := nameAt(d.text, at)
		if from == to {
			e.say("there is no name here")
			return
		}
		e.promptRename(d.text.Text(from, to))
		return
	}
	e.ask(question{method: "prepareRename", provider: "rename", what: what, read: func(s *server, answer json.RawMessage) (func(*Editor), error) {
		can, err := lsp.ParseRenameable(answer)
		if err != nil {
			return nil, err
		}
		return func(e *Editor) {
			if can == nil {
				e.say("this cannot have another name")
				return
			}
			name := can.Name
			if name == "" {
				from, to := nameAt(d.text, at)
				if can.Range != nil {
					from, to = s.client.Encoding().Offset(d.text, can.Range.Start), s.client.Encoding().Offset(d.text, can.Range.End)
				}
				name = d.text.Text(from, to)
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
			return e.editAnswer(fmt.Sprintf("%s is now %s", name, to), answer, asked)(s)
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
		// Without these some offer to open web pages, and other things of their own.
		"context": map[string]any{"diagnostics": found, "only": []string{"quickfix", "refactor", "source.organizeImports", "source.fixAll", "source.addTest"}},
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
				e.say("there is nothing that %s can do here", s.key.name)
			default:
				e.chooseAction(s, actions, asked)
			}
		}, nil
	})
}

func (e *Editor) chooseAction(s *server, actions []lsp.Action, asked map[string]int) {
	slices.SortStableFunc(actions, func(a, b lsp.Action) int { return actionRank(a) - actionRank(b) })
	p := &Picker{Title: "Actions"}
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
		e.fail(fmt.Errorf("%s has ended", s.key.name))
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
	if a.Edit != nil || a.Command == nil {
		do, err := e.editAnswer(a.Title, a.Edit, asked)(s)
		if err != nil {
			e.fail(err)
			return
		}
		do(e)
		if e.statusErr {
			return
		}
	}
	if a.Command == nil {
		return
	}
	s.commands++
	gone := s.gone
	messages := e.messages
	s.client.Call(context.Background(), "workspace/executeCommand", a.Command, func(_ json.RawMessage, err error) {
		select {
		case messages <- commandDone{s, a.Title, serverError(s, err)}:
		case <-gone:
		}
	})
}

// commandDone is sent when a server has done what it was told to.
type commandDone struct {
	s    *server
	what string
	err  error
}

func (c commandDone) apply(e *Editor) {
	c.s.commands--
	if c.err != nil {
		e.fail(c.err)
	} else if e.status == "" {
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
	if w.s.commands == 0 {
		w.reply(errors.New("nobody asked for it"))
		return
	}
	files, err := lsp.ParseWorkspaceEdit(w.edit)
	changes, changed := 0, 0
	if err == nil {
		changes, changed, err = e.applyEdits(w.s, e.versions(), files)
	}
	w.reply(err)
	if err != nil {
		e.fail(err)
	} else {
		e.sayEdits(w.s.key.name, changes, changed)
	}
	e.settle()
}

// waitFor asks a server something and waits for the answer. What else comes in
// meanwhile is seen to, as the answer is behind it.
func (e *Editor) waitFor(s *server, method string, params any, limit time.Duration) (json.RawMessage, error) {
	type reply struct {
		data json.RawMessage
		err  error
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	done := make(chan reply, 1)
	s.client.Call(ctx, method, params, func(data json.RawMessage, err error) { done <- reply{data, err} })
	for {
		select {
		case r := <-done:
			if ctx.Err() != nil {
				r.err = errNoAnswer
			}
			return r.data, serverError(s, r.err)
		case m := <-e.messages:
			e.Handle(m)
		case <-ctx.Done():
			return nil, serverError(s, errNoAnswer)
		}
	}
}

// formatForSave does what is to be done to a text before it is written. That
// there is no server for it is no error: many files are edited without one.
func (e *Editor) formatForSave(d *Document) error {
	l := e.options.Languages[d.Language()]
	var first error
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
	for _, s := range d.servers {
		if s.client == nil {
			continue
		}
		if !s.ready {
			return nil, fmt.Errorf("%s is still starting", s.key.name)
		}
		if s.client.Provides(name) {
			return s, nil
		}
	}
	return nil, nil
}

// format lays out a document, with a program if there is one in the settings, or
// else with the language server.
func (e *Editor) format(d *Document, limit time.Duration) error {
	if program := e.options.Languages[d.Language()].Formatter; len(program) > 0 {
		out, err := runFormatter(program, d, limit)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(program[0]), err)
		}
		c, err := edit.NewChangeSet(d.text.Len(), differenceByLine(d.text.String(), d.withEnds(out))...)
		if err != nil {
			return err
		}
		if !c.Empty() {
			e.changeWhole(d, c)
		}
		return nil
	}
	s, err := d.provider("documentFormattingProvider")
	if err != nil {
		return err
	}
	if s == nil {
		return errors.New("there is nothing to format this with: :languages-open has a formatter for each language")
	}
	enc, version := s.client.Encoding(), d.version
	answer, err := e.waitFor(s, "textDocument/formatting", map[string]any{
		"textDocument": map[string]any{"uri": d.uri},
		"options":      map[string]any{"tabSize": d.IndentWidth(), "insertSpaces": d.indent != "\t"},
	}, limit)
	if err != nil {
		return err
	}
	edits, err := lsp.ParseTextEdits(answer)
	if err != nil {
		return serverError(s, err)
	}
	c, err := d.changeOf(enc, &version, edits)
	if err != nil {
		return serverError(s, err)
	}
	if !c.Empty() {
		e.changeWhole(d, c)
	}
	return nil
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
	if a.Edit == nil && s.client != nil && s.client.Resolves("codeActionProvider") {
		if answer, err = e.waitFor(s, "codeAction/resolve", a.Raw, limit); err != nil {
			return err
		}
		if a, err = lsp.ParseAction(answer); err != nil {
			return serverError(s, err)
		}
	}
	files, err := lsp.ParseWorkspaceEdit(a.Edit)
	if err == nil {
		_, _, err = e.applyEdits(s, asked, files)
	}
	return err
}

// runFormatter gives the text to a program, and returns what it makes of it.
func runFormatter(program []string, d *Document, limit time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, program[0], program[1:]...)
	cmd.WaitDelay = 100 * time.Millisecond
	if dir := filepath.Dir(d.path); d.path != "" {
		if _, err := os.Stat(dir); err == nil {
			cmd.Dir = dir // for it to find its settings
		}
	}
	var out, said bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(d.text.String()), &out, &said
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", errNoAnswer
	}
	if err != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(said.String()), "\n"); line != "" {
			return "", errors.New(line)
		}
		return "", err
	}
	if out.Len() == 0 && strings.TrimSpace(d.text.String()) != "" {
		return "", errors.New("it gave nothing back")
	}
	return out.String(), nil
}

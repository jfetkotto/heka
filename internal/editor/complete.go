package editor

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// Completion is what what is being typed can become, in a menu at the cursor.
// Keys that choose from it are not a part of a macro, or of what is repeated:
// see accepted.
type Completion struct {
	view  *View
	doc   *Document
	start int // where the word begins

	cancel  context.CancelFunc
	ctx     context.Context
	waiting int  // for how many servers
	asked   bool // by a key, and so there is to be a message if there is nothing
	trigger string
	lists   []*completionList
	paths   *pathList // or nil if the cursor is not at a path

	words     *wordList // of the open buffers, or nil as long as they were not looked for
	searching bool      // whether they are being looked for
	byKey     bool      // whether a key asked for the menu, even if there was more typed since
	settled   bool      // whether all that is waited for has come once, or has had the time to

	items   []*CompletionItem // that go with what is typed, the best first
	version int               // of the document that they are for
	chosen  int               // or -1

	X, Y, W, H int
	LabelW     int // how much of the width the first column has
	DetailW    int
	top        int
	about      *Hover // about the chosen one, or nil
	// read has what was made of what there is to say about items. Any key can ask for it, and it
	// can have code in it to parse.
	read map[aboutItem]*Hover
}

// aboutItem is all that what is said about an item is made of.
type aboutItem struct {
	code, doc string
	plain     bool
}

type completionList struct {
	s          *server
	version    int // of the document that it was asked for
	tried      int // the last one that the server was asked for, which could have failed
	incomplete bool
	items      []*CompletionItem
}

// CompletionItem is something to choose.
type CompletionItem struct {
	lsp.Completion
	s        *server // or nil for a snippet of the user's, a path or a word
	path     bool
	word     bool // whether it is a word of an open buffer, of which nothing more is known
	list     *completionList
	from, to int // what it takes the place of
	over     int // to, if what comes after the cursor is to go as well, or less
	rank     int
	resolved bool // whether the server was asked for the rest
	full     bool // whether that is here
	refused  bool // whether the server had none of it to give
}

// resolves reports whether the server can have more of the item if it is asked for that.
func (it *CompletionItem) resolves() bool {
	return it.s != nil && it.s.client != nil && it.s.client.Resolves("completionProvider")
}

// same reports whether two items are the same, which can be in two lists of a server.
func (it *CompletionItem) same(as *CompletionItem) bool {
	return it == as || it.s == as.s && it.Label == as.Label && it.Text == as.Text
}

// Beside returns what to show beside the label, which of some servers is made for
// that.
func (it *CompletionItem) Beside() string {
	if it.Signature != "" || it.Origin != "" {
		return it.Origin
	}
	return it.Detail
}

const (
	completionRows = 10
	maxLabel       = 40
	maxDetail      = 30
)

// Completion returns the menu, or nil if there is none to show.
func (e *Editor) Completion() *Completion {
	if c := e.completion; c != nil && len(c.items) > 0 && c.H > 0 {
		return c
	}
	return nil
}

// Rows returns the items in sight, and which of them is chosen or -1.
func (c *Completion) Rows() (items []*CompletionItem, chosen int) {
	return c.items[c.top:min(c.top+c.H, len(c.items))], c.chosen - c.top
}

// Place returns the first item in sight, and how many there are.
func (c *Completion) Place() (top, all int) { return c.top, len(c.items) }

// About returns what there is to say about the chosen item, or nil.
func (c *Completion) About() *Hover {
	if c.about == nil || c.about.H < 3 {
		return nil
	}
	return c.about
}

func (e *Editor) closeCompletion() {
	if c := e.completion; c != nil {
		c.cancel()
		e.completion = nil
	}
}

// playingBack reports whether keys come from a macro or a repeat. They know what
// they want, and do not wait for a server.
func (e *Editor) playingBack() bool { return len(e.repeats.playing) > 0 || e.repeats.repeating }

// complete finds what the word at the cursor can become. trigger is the
// character that asks for it, or "".
func (e *Editor) complete(trigger string, asked bool) {
	e.closeCompletion()
	if e.playingBack() {
		return
	}
	v := e.view
	at := v.sel.Primary().Head
	lineStart := v.doc.text.LineStart(v.doc.text.Line(at))
	c := &Completion{view: v, doc: v.doc, start: lineStart + wordBefore(v.doc.text.Text(lineStart, at)), asked: asked, byKey: asked, trigger: trigger, chosen: -1}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	e.completion = c
	for _, s := range v.doc.servers {
		e.askCompletion(c, s)
	}
	if q := e.pathAtCursor(asked); q != nil {
		e.askPaths(c, q)
	}
	if c.settled = c.waiting == 0; !c.settled && e.options.Completion.Words {
		send := e.sender(c.ctx)
		time.AfterFunc(serversFirst, func() { send(waitedEnough{c}) })
	}
	e.updateCompletion()
	e.nothingToComplete()
}

// answered is called for each thing that was waited for, once it is here.
func (c *Completion) answered() {
	c.waiting--
	c.settled = c.settled || c.waiting == 0
}

// nothingToComplete says so, if a key asked.
func (e *Editor) nothingToComplete() {
	if c := e.completion; c != nil && c.asked && c.waiting == 0 && !c.searching && len(c.items) == 0 {
		e.closeCompletion()
		e.say("there is nothing that this could become")
	}
}

type completed struct {
	c    *Completion
	list *completionList
	err  error
}

func (e *Editor) askCompletion(c *Completion, s *server) {
	const provider = "completionProvider"
	if s.client == nil || !s.ready || !s.client.Provides(provider) || c.trigger != "" && !s.client.Triggers(provider, c.trigger) {
		return
	}
	about := map[string]any{"triggerKind": 1}
	if slices.ContainsFunc(c.lists, func(l *completionList) bool { return l.s == s && l.incomplete }) {
		about = map[string]any{"triggerKind": 3} // for the rest of those
	}
	if c.trigger != "" {
		about = map[string]any{"triggerKind": 2, "triggerCharacter": c.trigger}
	}
	d := c.doc
	params := map[string]any{
		"textDocument": map[string]any{"uri": d.uri},
		"position":     s.client.Encoding().Position(d.text, c.view.sel.Primary().Head),
		"context":      about,
	}
	list := &completionList{s: s, version: d.version, tried: d.version}
	c.waiting++
	send := e.sender(c.ctx)
	s.client.Call(c.ctx, "textDocument/completion", params, func(answer json.RawMessage, err error) {
		var items []lsp.Completion
		if err == nil {
			items, list.incomplete, err = lsp.ParseCompletions(answer)
		}
		for _, it := range items {
			list.items = append(list.items, &CompletionItem{Completion: it, s: s, list: list})
		}
		send(completed{c, list, serverError(s, err)})
	})
}

func (m completed) apply(e *Editor) {
	c := m.c
	if e.completion != c {
		return
	}
	c.answered()
	if m.err != nil {
		if c.asked {
			e.fail(m.err)
		}
		for _, l := range c.lists {
			if l.s == m.list.s {
				l.tried = m.list.version // or it would be asked for ever
			}
		}
	} else {
		c.lists = slices.DeleteFunc(c.lists, func(l *completionList) bool { return l.s == m.list.s })
		c.lists = append(c.lists, m.list)
	}
	e.refreshCompletion()
	e.updateCompletion()
	e.nothingToComplete()
}

// refreshCompletion asks again where there can be more for what has been typed
// since. There is one question at a time, however fast the typing is.
func (e *Editor) refreshCompletion() {
	c := e.completion
	if c.waiting > 0 {
		return
	}
	for _, l := range c.lists {
		if l.incomplete && l.tried != c.doc.version {
			c.trigger = "" // there is more than that by now
			e.askCompletion(c, l.s)
		}
	}
}

// followCompletion keeps the menu right when something other than a key changes the text, such
// as a server that lays it out: what the items take the place of can then be elsewhere.
func (e *Editor) followCompletion() {
	c := e.completion
	switch {
	case c == nil:
	case c.view != e.view || c.doc != e.view.doc || e.mode != Insert:
		e.closeCompletion()
	case c.version != c.doc.version:
		e.updateCompletion()
	}
}

// updateCompletion finds what goes with what is typed.
func (e *Editor) updateCompletion() {
	c := e.completion
	c.version = c.doc.version
	t, at := c.doc.text, c.view.sel.Primary().Head
	lineStart := t.LineStart(t.Line(at))
	lineEnd := t.LineEnd(t.Line(at))
	ahead := t.Text(at, min(lineEnd, at+maxPath))
	wordEnd := at + len(ahead) - len(strings.TrimLeftFunc(ahead, func(c rune) bool { return classify(c) == wordChar }))
	var was *CompletionItem
	if c.chosen >= 0 {
		was = c.items[c.chosen]
	}
	c.items, c.chosen = nil, -1
	for _, l := range c.lists {
		move, old, ok := c.doc.since(l.version)
		if !ok || l.s.client == nil {
			continue
		}
		enc := l.s.client.Encoding()
		type extent struct{ from, to int }
		seen := map[lsp.Range]extent{} // it is the same for most
		where := func(r lsp.Range) extent {
			x, ok := seen[r]
			if !ok {
				x = extent{move(enc.Offset(old, r.Start), edit.Before), move(enc.Offset(old, r.End), edit.After)}
				seen[r] = x
			}
			return x
		}
		for _, it := range l.items {
			it.from, it.to, it.over = c.start, at, wordEnd
			if it.Range != nil {
				x := where(*it.Range)
				it.from, it.to, it.over = x.from, max(x.to, at), 0
			}
			if it.Replace != nil {
				it.over = where(*it.Replace).to
			}
			if it.over > lineEnd {
				it.over = 0
			}
			if it.from < lineStart || it.from > at || it.to > lineEnd {
				continue
			}
			typed := t.Text(it.from, at)
			if it.rank, ok = completionRank(typed, it.Filter); ok && !(typed == it.Text && len(it.Edits) == 0) {
				c.items = append(c.items, it)
			}
		}
	}
	if c.trigger == "" {
		c.items = append(c.items, e.userSnippets(t.Text(lineStart, at), at, c.asked)...)
	}
	c.items = append(c.items, e.pathItems(c)...)
	c.items = append(c.items, e.wordItems(c, wordEnd, c.items)...)
	slices.SortStableFunc(c.items, func(a, b *CompletionItem) int {
		if n := cmp.Compare(a.rank, b.rank); n != 0 {
			return n
		}
		if n := cmp.Compare(btoi(a.word), btoi(b.word)); n != 0 {
			return n
		}
		if a.Preselect != b.Preselect {
			if a.Preselect {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Sort, b.Sort)
	})
	if was != nil {
		c.chosen = slices.IndexFunc(c.items, was.same)
	}
	if c.chosen < 0 {
		c.top = 0
	}
	e.aboutChosen()
	e.placeCompletion()
}

// completionRank returns how well an item goes with what is typed: the less the
// better.
func completionRank(typed, item string) (int, bool) {
	if strings.HasPrefix(item, typed) {
		return 0, true
	}
	lower, in := strings.ToLower(typed), strings.ToLower(item)
	switch {
	case strings.HasPrefix(in, lower):
		return 1, true
	case strings.Contains(in, lower):
		return 2, true
	}
	for _, c := range lower {
		i := strings.IndexRune(in, c)
		if i < 0 {
			return 0, false
		}
		in = in[i+len(string(c)):]
	}
	return 3, true
}

// userSnippets returns the snippets whose prefix is being typed at the end of a
// line so far. If nothing is, they are all there only if asked for.
func (e *Editor) userSnippets(line string, at int, asked bool) (out []*CompletionItem) {
	if !e.options.Completion.Snippets {
		return nil
	}
	lang := e.view.doc.Language()
	word := line[wordBefore(line):]
	more := line[strings.LastIndexFunc(line, unicode.IsSpace)+1:] // a prefix can have more in it than letters
	for _, s := range e.options.Snippets {
		if s.Language != "" && s.Language != lang {
			continue
		}
		typed := word
		if len(more) > len(word) && strings.HasPrefix(s.Prefix, more) {
			typed = more
		}
		rank, ok := completionRank(typed, s.Prefix)
		// Without being asked, only what is being typed for sure.
		if !ok || !asked && (typed == "" || rank > 1) {
			continue
		}
		doc := s.Doc
		if doc == s.Prefix {
			doc = "" // it has no other name
		}
		out = append(out, &CompletionItem{
			Completion: lsp.Completion{Label: s.Prefix, Kind: "snippet", Text: s.Body, Snippet: true, Sort: s.Prefix, Filter: s.Prefix, Doc: lsp.Hover{Text: doc, Plain: true}},
			from:       at - len(typed), to: at, rank: rank, resolved: true,
		})
	}
	return out
}

// choose goes through the items. Between the last and the first none is chosen.
func (e *Editor) chooseCompletion(by int) {
	c := e.completion
	n := len(c.items) + 1
	c.chosen = (c.chosen+1+by+n)%n - 1
	e.aboutChosen()
	e.placeCompletion()
}

type resolved struct {
	c    *Completion
	item *CompletionItem
	more lsp.Completion
	err  error
}

func (r resolved) apply(e *Editor) {
	it := r.item
	if r.err != nil {
		it.refused = true
		return
	}
	if r.more.Doc.Text != "" {
		it.Doc = r.more.Doc
	}
	it.Detail = cmp.Or(r.more.Detail, it.Detail)
	it.full = true
	if len(it.Edits) == 0 {
		it.Edits = r.more.Edits
	}
	if it.Command == nil {
		it.Command = r.more.Command
	}
	if c := e.completion; c == r.c && c.chosen >= 0 && c.chosen < len(c.items) && c.items[c.chosen] == it {
		e.aboutChosen()
		e.placeCompletion()
	}
}

// askRest asks the server for the rest of an item, if there can be more and it has not been asked.
func (e *Editor) askRest(c *Completion, it *CompletionItem) {
	if it.resolved || !it.resolves() {
		return
	}
	it.resolved = true
	send := e.sender(c.ctx)
	it.s.client.Call(c.ctx, "completionItem/resolve", it.Raw, func(answer json.RawMessage, err error) {
		var more lsp.Completion
		if err == nil {
			more, err = lsp.ParseCompletion(answer)
		}
		send(resolved{c, it, more, err})
	})
}

// restAtOnce is how long the rest of an item is waited for before that is put in. It is no longer
// than one can take for the time that a key takes.
const restAtOnce = 300 * time.Millisecond

// withRest waits a moment for the rest of an item, such as an import that it needs. To ask for it
// after the item is put in can be too late: rust-analyzer looks for the item in the text as it is
// then, and finds none. So it also has to be one of the newest list, if one is on its way for what
// was typed last. What comes in meanwhile can change the menu, so the item is given back as it is
// there now, or nil if it is not there any more.
func (e *Editor) withRest(c *Completion, it *CompletionItem) *CompletionItem {
	limit := time.After(restAtOnce)
	for {
		if e.completion != c {
			return nil
		}
		if !slices.Contains(c.items, it) {
			i := slices.IndexFunc(c.items, it.same)
			if i < 0 {
				return nil
			}
			it = c.items[i]
		}
		if it.full || !it.resolves() {
			return it
		}
		if newer := it.list.incomplete && c.waiting > 0; !newer {
			if it.refused {
				return it
			}
			e.askRest(c, it)
		}
		select {
		case m := <-e.messages:
			e.Handle(m)
		case <-limit:
			return it // it can still come after it
		}
	}
}

// aboutChosen finds what there is to say about the chosen item, which a server
// can have to be asked for.
func (e *Editor) aboutChosen() {
	c := e.completion
	c.about = nil
	if c.chosen < 0 || !e.options.Completion.Documentation {
		return
	}
	it := c.items[c.chosen]
	e.askRest(c, it)
	if it.path || it.word {
		return // the name says it all
	}
	of := aboutItem{it.Detail, it.Doc.Text, it.Doc.Plain}
	if it.s == nil {
		of.code = strings.ReplaceAll(it.Text, "\t", "    ")
	}
	if h, ok := c.read[of]; ok {
		c.about = h
		return
	}
	var blocks []block
	if it.s == nil {
		blocks = append(blocks, codeBlock(strings.Split(of.code, "\n"), c.doc.Language()))
	} else if of.code != "" {
		blocks = append(blocks, codeBlock([]string{of.code}, c.doc.Language()))
	}
	if about := hoverBlocks(it.Doc); len(about) > 0 {
		if len(blocks) > 0 {
			blocks = append(blocks, block{rule: true})
		}
		blocks = append(blocks, about...)
	}
	if len(blocks) > 0 {
		c.about = &Hover{blocks: blocks, Fixed: true}
	}
	if c.read == nil {
		c.read = map[aboutItem]*Hover{}
	}
	c.read[of] = c.about
}

// placeCompletion gives the menu its place: below the cursor, or above if there
// is more room, with what is said about the chosen item beside it.
func (e *Editor) placeCompletion() {
	c := e.completion
	if c == nil || e.w == 0 || len(c.items) == 0 {
		return
	}
	v := c.view
	c.LabelW, c.DetailW = 0, 0
	kind := 0
	for _, it := range c.items {
		c.LabelW = max(c.LabelW, min(text.Width(it.Label+it.Signature), maxLabel))
		c.DetailW = max(c.DetailW, min(text.Width(it.Beside()), maxDetail))
		kind = max(kind, text.Width(it.Kind))
	}
	c.W = c.LabelW + kind + 3
	if c.DetailW > 0 {
		c.W += c.DetailW + 1
	}
	if c.W > e.w {
		c.W, c.DetailW = min(c.W-c.DetailW-1, e.w), 0
	}
	at := v.sel.Primary().Head
	row, _ := v.at(at)
	row += v.Y
	above, below := row, e.h-row-2 // the last row has messages
	c.H = min(len(c.items), completionRows)
	up := c.H > below && above > below
	if up {
		c.H = min(c.H, above)
		c.Y = row - c.H
	} else {
		c.H = max(min(c.H, below), 0)
		c.Y = row + 1
	}
	start := c.start
	if c.items[0].path {
		start = c.items[0].from
	}
	_, x := v.at(min(start, at))
	c.X = max(min(v.X+v.Gutter+x-1, e.w-c.W), 0)
	if c.chosen >= 0 {
		c.top = max(min(c.top, c.chosen), c.chosen-c.H+1)
	}
	c.top = max(min(c.top, len(c.items)-c.H), 0)

	if h := c.about; h != nil {
		right := e.w - c.X - c.W
		room := max(right, c.X)
		h.H = 0
		if room < 24 {
			return
		}
		h.lay(min(room-4, 70))
		h.W = min(h.widest()+4, room)
		h.X = c.X + c.W
		if right < c.X {
			h.X = c.X - h.W
		}
		if up {
			h.H = min(len(h.lines)+2, max(completionRows+2, c.H), row)
			h.Y = row - h.H
		} else {
			h.H = min(len(h.lines)+2, max(completionRows+2, c.H), below)
			h.Y = row + 1
		}
	}
}

// menuKey takes the keys that are for the menu. If one is chosen to be put in, it
// returns that, and whether the key is then done with.
func (e *Editor) menuKey(k term.KeyEvent) (a *accepted, done bool) {
	c := e.Completion()
	if c == nil || e.mode != Insert || e.node != nil || e.onChar != nil || e.hover != nil {
		return nil, false
	}
	if c.chosen >= 0 && k.Text != "" && e.options.Completion.CommitCharacters {
		if it := c.items[c.chosen]; it.commits(k.Text) {
			// Some have the ( that commits them at the place to go on from.
			before, _, stops := strings.Cut(it.Text, "$")
			return e.acceptable(it, false), it.Snippet && stops && strings.HasSuffix(before, k.Text)
		}
	}
	switch k.String() {
	case "C-n", "down":
		e.chooseCompletion(1)
	case "C-p", "up":
		e.chooseCompletion(-1)
	case "tab", "S-tab":
		if e.fill != nil {
			// In a snippet it goes on to the next stop, with what is chosen.
			if c.chosen >= 0 {
				return e.acceptable(c.items[c.chosen], false), false
			}
			return nil, false
		}
		if k.String() == "tab" {
			e.chooseCompletion(1)
		} else {
			e.chooseCompletion(-1)
		}
	case "ret":
		if c.chosen < 0 {
			return nil, false
		}
		return e.acceptable(c.items[c.chosen], false), true
	case "C-y":
		return e.acceptable(c.items[max(c.chosen, 0)], false), true
	case "A-ret":
		return e.acceptable(c.items[max(c.chosen, 0)], true), true
	case "C-e":
		e.closeCompletion()
	default:
		return nil, false
	}
	return nil, true
}

// commits reports whether a character that is typed puts the item in first.
func (it *CompletionItem) commits(char string) bool {
	if it.Commit != nil || it.s == nil || it.s.client == nil {
		return slices.Contains(it.Commit, char)
	}
	return slices.Contains(it.s.client.Commits(), char)
}

// acceptable returns what it is to put an item in. Whether what comes after the
// cursor stays is as the settings have it, or the other way round.
func (e *Editor) acceptable(it *CompletionItem, otherWay bool) *accepted {
	if it = e.withRest(e.completion, it); it == nil {
		e.fail(errMeanwhile)
		return nil
	}
	d, at := e.view.doc, e.view.sel.Primary().Head
	to := it.to
	if e.options.Completion.Replace != otherWay {
		to = max(to, it.over)
	}
	a := &accepted{text: it.Text, snippet: it.Snippet, asIs: it.AsIs, path: it.path, before: d.text.Text(it.from, at), after: d.text.Text(at, to), rest: e.restOf(it)}
	if len(it.Edits) == 0 {
		return a
	}
	move, old, ok := d.since(it.list.version)
	if !ok || it.s.client == nil {
		return a
	}
	enc := it.s.client.Encoding()
	var rest []edit.Change // in the old text
	from := it.from
	for _, x := range it.Edits {
		c := edit.Change{From: enc.Offset(old, x.Range.Start), To: enc.Offset(old, x.Range.End), Text: x.Text}
		// One that deletes what is right before is a part of it, and has to be made
		// wherever this is repeated.
		if c.Text == "" && c.From < c.To && move(c.To, edit.Before) == it.from {
			from = min(from, move(c.From, edit.Before))
			continue
		}
		rest = append(rest, c)
	}
	a.before = d.text.Text(from, at)
	if len(rest) == 0 {
		return a
	}
	version := it.list.version
	a.edits = func(d *Document) []edit.Change {
		move, _, ok := d.since(version) // with this put in by now
		if !ok {
			return nil
		}
		var out []edit.Change
		for _, c := range rest {
			c.From, c.To, c.Text = move(c.From, edit.Before), move(c.To, edit.Before), d.withEnds(c.Text)
			out = append(out, c)
		}
		slices.SortStableFunc(out, func(a, b edit.Change) int { return cmp.Compare(a.From, b.From) })
		return out
	}
	return a
}

// restOf returns what there is to do once an item is put in, or nil: what else the
// server has for it, which need not be known yet, and what it then does itself.
func (e *Editor) restOf(it *CompletionItem) func() {
	s := it.s
	if s == nil || s.client == nil {
		return nil
	}
	if it.full || !it.resolves() {
		if it.Command == nil {
			return nil
		}
		return func() { e.runRest(s, it.Command) }
	}
	return func() {
		// Nobody waits for it, as most have nothing more.
		ctx, cancel := context.WithTimeout(context.Background(), restLimit)
		d, send := e.view.doc, e.sender(ctx)
		m := restFound{s: s, d: d, item: it, revision: d.history.At()}
		s.client.Call(ctx, "completionItem/resolve", it.Raw, func(answer json.RawMessage, err error) {
			defer cancel()
			if err == nil {
				if m.more, err = lsp.ParseCompletion(answer); err == nil {
					send(m)
				}
			}
		})
	}
}

// restLimit is how long what belongs to a completion can take to come. Later it
// would be a surprise.
const restLimit = 10 * time.Second

func (e *Editor) runRest(s *server, c *lsp.Command) {
	if s.client != nil && s.client.Runs(c.Name) {
		e.runCommand(s, "", c)
	}
}

// restFound is what belongs to an item that has been put in.
type restFound struct {
	s        *server
	d        *Document
	item     *CompletionItem
	more     lsp.Completion
	revision int
}

func (m restFound) apply(e *Editor) {
	d := m.d
	// It can have been undone by now, with something else in its place.
	if m.s.client == nil || !slices.Contains(e.docs, d) || !d.history.Within(d.history.At(), m.revision) {
		return
	}
	if len(m.item.Edits) == 0 && len(m.more.Edits) > 0 {
		c, err := d.changeOf(m.s.client.Encoding(), &m.item.list.version, m.more.Edits)
		if err != nil {
			e.fail(fmt.Errorf("what belongs to %s is not added: %w", m.item.Label, err))
			return
		}
		if e.view.doc == d && e.mode == Insert {
			e.apply(c, e.view.sel.Map(c)) // a part of what is being typed
		} else {
			e.changeWhole(d, c)
		}
		e.settle()
	}
	if command := cmp.Or(m.item.Command, m.more.Command); command != nil {
		e.runRest(m.s, command)
	}
}

// inComment reports whether what is right before an offset is in a comment.
func (d *Document) inComment(at int) bool {
	// The tree can be some characters behind, and has nothing for those alone.
	for _, s := range d.Highlights(d.text.LineStart(d.text.Line(at)), at) {
		if s.From < at && at <= s.To && strings.HasPrefix(s.Scope, "comment") {
			return true
		}
	}
	return false
}

// typedAhead is called after each input of the user's, to see what could help
// with the next.
func (e *Editor) typedAhead(in input, doc *Document, version int) {
	if e.mode != Insert || e.prompt != nil || e.picker != nil {
		e.closeCompletion()
		e.closeSignature()
		return
	}
	d := e.view.doc
	changed := d == doc && d.version != version
	c := e.completion
	if c != nil && (c.view != e.view || c.doc != d) {
		e.closeCompletion()
		c = nil
	}
	key := in.key.String()
	typed := !in.pasted && in.accept == nil && in.key.Text != "" && changed && key != "ret" && key != "tab"
	at := e.view.sel.Primary().Head
	switch {
	case key == "C-x":
		// It has just been asked for.
	case typed:
		char := in.key.Text
		if e.options.Completion.Auto && e.completes(char) && !d.inComment(at) {
			e.complete(char, false)
		} else if e.typedPath(char) {
			// It has done all there is to do.
		} else if classify([]rune(char)[0]) != wordChar {
			e.closeCompletion()
		} else if c != nil {
			c.asked = false
			e.refreshCompletion()
			e.updateCompletion()
		} else if e.options.Completion.Auto && e.longEnough(at) && !d.inComment(at) {
			e.complete("", false)
		}
	case in.accept != nil && in.accept.path && strings.HasSuffix(in.accept.text, "/"):
		e.complete("/", false) // what is in that directory
	case c != nil && changed && c.paths != nil && (key == "backspace" || key == "C-h" || key == "S-backspace") && c.paths.same(e.pathAtCursor(c.asked)):
		e.refreshCompletion()
		e.updateCompletion()
	case c != nil && changed && (key == "backspace" || key == "C-h" || key == "S-backspace") && at >= c.start && (at > c.start || c.trigger != "" || c.asked):
		e.refreshCompletion()
		e.updateCompletion()
	case c != nil:
		e.closeCompletion()
	}
	e.followSignature(typed || in.accept != nil, in.key.Text)
	if typed {
		e.formatTyped(in.key.Text)
	} else if key == "ret" && changed && in.accept == nil {
		e.formatTyped("\n")
	}
}

// completes reports whether a character asks for a completion by itself.
func (e *Editor) completes(char string) bool {
	return slices.ContainsFunc(e.view.doc.servers, func(s *server) bool {
		return s.client != nil && s.ready && s.client.Triggers("completionProvider", char)
	})
}

// longEnough reports whether enough of a word is typed for there to be something
// to choose from that is worth a look. A number is none, nor are the digits of a
// literal such as 'hff.
func (e *Editor) longEnough(at int) bool {
	t := e.view.doc.text
	line := t.Text(t.LineStart(t.Line(at)), at)
	start := wordBefore(line)
	word := []rune(line[start:])
	return len(word) >= e.options.Completion.Length && !unicode.IsDigit(word[0]) && !strings.HasSuffix(line[:start], "'")
}

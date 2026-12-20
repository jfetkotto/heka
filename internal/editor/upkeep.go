package editor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/sourcegraph/jsonrpc2"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
)

// upkeep is something that a server is asked of a document for as long as that is
// in view, and again whenever it changes: what the words in it are, or what else
// to show in it. As with the syntax, what there is can be of a text from some
// edits ago, and is moved to where things are now.
type upkeep struct {
	s       *server
	kind    upkeepKind
	pull    lsp.Pull         // which diagnostics, if it is those
	support lsp.TokenSupport // for the tokens

	tokens []lsp.Token
	hints  []InlayHint
	data   lsp.TokenData // what the tokens were made of
	have   bool
	since  edit.ChangeSet // what has changed since the text that they are of

	asked      bool // whether it ever was, with what follows
	version    int
	lines      [2]int // the first and the last
	sinceAsked edit.ChangeSet
	cancel     context.CancelFunc // nil if nothing is on its way
	run        int

	stale  bool // the server says that it has others now
	waits  bool // until nothing has changed for a while
	due    bool // it has waited
	failed int  // in a row
}

type upkeepKind int

const (
	tokens upkeepKind = iota
	inlays
	colours
	pulls
)

func (k upkeepKind) String() string {
	return [...]string{"semantic tokens", "inlay hints", "colours", "diagnostics"}[k]
}

const (
	// upkeepDelay is how long nothing is to be typed before a server is asked
	// again. Until then the syntax has the colours of what is new.
	upkeepDelay = 200 * time.Millisecond
	// maxUpkeepFails is how often to try again if the server has no time.
	maxUpkeepFails = 10
	// wholeText is how long a text can be for all of it to be asked about, if the
	// server can do with a part.
	wholeText = 1 << 19
)

func (u *upkeep) change(c edit.ChangeSet) {
	if u.have {
		u.since = u.since.Compose(c)
	}
	if u.cancel != nil {
		u.sinceAsked = u.sinceAsked.Compose(c)
	}
}

func (u *upkeep) stop() {
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
	}
}

// dropUpkeep forgets what servers were asked, all of them if s is nil.
func (d *Document) dropUpkeep(s *server) {
	d.upkeep = slices.DeleteFunc(d.upkeep, func(u *upkeep) bool {
		if s != nil && u.s != s {
			return false
		}
		u.stop()
		return true
	})
}

// keepUp asks the servers for what is missing, or out of date, of what is in view.
func (e *Editor) keepUp() {
	var seen []*Document
	for _, v := range e.views {
		d := v.doc
		if v.height == 0 || slices.Contains(seen, d) {
			continue
		}
		seen = append(seen, d)
		first, last := math.MaxInt, 0
		for _, o := range e.views {
			if o.doc == d {
				first, last = min(first, o.top), max(last, o.LineAt(o.height))
			}
		}
		for _, s := range d.servers {
			if !s.ready || s.client == nil {
				continue
			}
			if e.options.SemanticHighlighting && s.client.Provides("semanticTokensProvider") {
				e.keepUpWith(d, s, tokens, lsp.Pull{}, first, last)
			}
			if e.options.InlayHints.Show && s.client.Provides("inlayHintProvider") {
				e.keepUpWith(d, s, inlays, lsp.Pull{}, first, last)
			}
			if e.options.ColourPreviews && s.client.Provides("colorProvider") {
				e.keepUpWith(d, s, colours, lsp.Pull{}, first, last)
			}
		}
	}
	// What is wrong counts also where it is not in view.
	for _, d := range e.docs {
		for _, s := range d.servers {
			if s.ready && s.client != nil {
				for _, p := range s.client.Pulls() {
					e.keepUpWith(d, s, pulls, p, 0, 0)
				}
			}
		}
	}
	e.pullProjects()
}

func (e *Editor) keepUpWith(d *Document, s *server, kind upkeepKind, pull lsp.Pull, first, last int) {
	i := slices.IndexFunc(d.upkeep, func(u *upkeep) bool { return u.s == s && u.kind == kind && u.pull.ID == pull.ID })
	if i < 0 {
		u := &upkeep{s: s, kind: kind, pull: pull}
		if kind == tokens {
			u.support = s.client.Tokens()
		}
		d.upkeep = append(d.upkeep, u)
		i = len(d.upkeep) - 1
	}
	u := d.upkeep[i]
	part := kind == inlays || kind == tokens && (!u.support.Full || u.support.Range && d.text.Len() > wholeText)
	if part && kind == tokens && !u.support.Range {
		return // it has tokens, but no way to get them
	}
	last = min(last, lastLine(d.text))
	covered := u.asked && u.lines[0] <= first && last <= u.lines[1]
	fresh := u.asked && u.version == d.version && !u.stale
	switch {
	case fresh && covered:
		return
	case u.due || !u.asked || fresh:
		// Some more than is in view, not to ask for every line scrolled.
		lines := [2]int{0, math.MaxInt}
		if part {
			n := last - first + 1
			lines = [2]int{max(first-n, 0), last + n}
		}
		e.askUpkeep(d, u, part, lines)
	case !u.waits:
		u.waits = true
		edits, gone, messages := e.edits, s.gone, e.messages
		time.AfterFunc(upkeepDelay*time.Duration(1+u.failed), func() {
			select {
			case messages <- upkeepDue{u, edits}:
			case <-gone:
			}
		})
	}
}

type upkeepDue struct {
	u     *upkeep
	edits int
}

func (m upkeepDue) apply(e *Editor) {
	m.u.waits = false
	m.u.due = e.edits == m.edits // or it waits again
	e.keepUp()
}

func (e *Editor) askUpkeep(d *Document, u *upkeep, part bool, lines [2]int) {
	u.stop()
	ctx, cancel := context.WithCancel(context.Background())
	u.asked, u.version, u.lines, u.cancel = true, d.version, lines, cancel
	u.stale, u.due, u.sinceAsked = false, false, unchanged(d.text.Len())
	u.run++

	t, enc, send := d.text, u.s.client.Encoding(), e.sender(ctx)
	m := upkept{d: d, u: u, run: u.run}
	params := map[string]any{"textDocument": map[string]any{"uri": d.uri}}
	if part {
		params["range"] = lsp.Range{Start: lsp.Position{Line: lines[0]}, End: enc.Position(t, t.LineEnd(min(lines[1], lastLine(t))))}
	}
	switch u.kind {
	case pulls:
		params["identifier"] = u.pull.ID
		if u.pull.ID == "" {
			delete(params, "identifier")
		}
		if was := u.s.pulled[pulledKey{u.pull.ID, d.path}]; was.id != "" {
			params["previousResultId"] = was.id
		}
		uri := d.uri
		u.s.client.Call(ctx, "textDocument/diagnostic", params, func(answer json.RawMessage, err error) {
			if m.err = err; err == nil {
				m.reports, m.err = lsp.ParseReport(uri, answer)
			}
			send(m)
		})
		return
	case colours:
		u.s.client.Call(ctx, "textDocument/documentColor", params, func(answer json.RawMessage, err error) {
			var all []lsp.ColourAt
			if m.err = err; err == nil {
				all, m.err = lsp.ParseColours(answer)
			}
			m.hints = previews(all, enc, t)
			send(m)
		})
		return
	case inlays:
		options := e.options.InlayHints
		u.s.client.Call(ctx, "textDocument/inlayHint", params, func(answer json.RawMessage, err error) {
			var all []lsp.InlayHint
			if m.err = err; err == nil {
				all, m.err = lsp.ParseInlayHints(answer)
			}
			m.hints = inlayHints(all, options, enc, t)
			send(m)
		})
		return
	}
	method, was, support := "textDocument/semanticTokens/full", u.data, u.support
	switch {
	case part:
		method = "textDocument/semanticTokens/range"
	case support.Delta && was.ID != "":
		method += "/delta"
		params["previousResultId"] = was.ID
	}
	u.s.client.Call(ctx, method, params, func(answer json.RawMessage, err error) {
		if m.err = err; err == nil {
			m.data, m.err = was.Update(answer)
		}
		m.tokens = m.data.Tokens(support, enc, t)
		if part {
			m.data.ID = "" // there is no delta to a part
		}
		send(m)
	})
}

// upkept is the answer to askUpkeep.
type upkept struct {
	d      *Document
	u      *upkeep
	run    int
	tokens []lsp.Token
	data   lsp.TokenData
	hints  []InlayHint
	// reports is what is wrong with it, and with others.
	reports []lsp.Report
	err     error
}

func (m upkept) apply(e *Editor) {
	u := m.u
	if u.run != m.run || u.cancel == nil || !slices.Contains(m.d.upkeep, u) {
		return
	}
	u.stop()
	if m.err != nil {
		if (lsp.AskAgain(m.err) || u.data.ID != "") && u.failed < maxUpkeepFails {
			u.stale = true
			u.failed++
		} else if !errors.Is(m.err, jsonrpc2.ErrClosed) {
			e.servers.log.Add(u.s.key.name, "no %s: %v", u.kind, m.err)
		}
		u.data = lsp.TokenData{} // all of them, the next time
		e.keepUp()
		return
	}
	u.failed = 0
	if u.kind == pulls {
		e.takeReports(u.s, u.pull.ID, m.reports, m.d, u.version)
		e.keepUp()
		return
	}
	u.tokens, u.data, u.hints = m.tokens, m.data, m.hints
	u.have, u.since = true, u.sinceAsked
	e.keepUp()
}

// outdated is sent when a server wants to be asked again about all documents.
type outdated struct {
	s    *server
	kind upkeepKind
}

func (m outdated) apply(e *Editor) {
	e.outdate(m.s, m.kind)
	e.keepUp()
}

// outdate has a server asked again about all documents.
func (e *Editor) outdate(s *server, kind upkeepKind) {
	for _, d := range e.docs {
		for _, u := range d.upkeep {
			if u.s == s && u.kind == kind {
				u.stale = true
			}
		}
	}
	if kind == pulls {
		s.outdateProject()
	}
}

// scopeOfType returns the theme scope for a type of token, or "" for one that is
// not in the protocol. Themes are written for the scopes of the syntax, which
// has other names for some of the types.
func scopeOfType(kind string) string {
	switch kind {
	case "namespace", "type", "variable", "function", "label", "keyword", "comment", "string", "operator":
		return kind
	case "class", "interface", "struct":
		return "type"
	case "enum":
		return "type.enum"
	case "enumMember":
		return "type.enum.variant"
	case "typeParameter":
		return "type.parameter"
	case "parameter":
		return "variable.parameter"
	case "property", "event":
		return "variable.other.member"
	case "method":
		return "function.method"
	case "macro":
		return "function.macro"
	case "decorator":
		return "attribute"
	case "modifier":
		return "keyword.storage.modifier"
	case "number":
		return "constant.numeric"
	case "regexp":
		return "string.regexp"
	}
	return ""
}

// tokenScope returns the scope for a token that the syntax takes for something
// else, or "" if that is to stay. A server knows what a name stands for. What is a
// keyword, a string or a comment the syntax tells in more detail.
func tokenScope(t lsp.Token, syntax string) string {
	scope := scopeOfType(t.Type)
	if scope == "" {
		return "semantic." + t.Type // themes can have it
	}
	has := func(m string) bool { return slices.Contains(t.Modifiers, m) }
	switch t.Type {
	case "keyword", "modifier", "comment", "string", "number", "regexp", "operator":
		root, _, _ := strings.Cut(syntax, ".")
		isName := slices.Contains([]string{"", "variable", "type", "function", "constructor", "namespace", "label"}, root)
		if !isName || strings.HasSuffix(syntax, ".builtin") {
			return ""
		}
		return scope
	case "variable":
		if has("readonly") {
			scope = "constant"
		}
	}
	if has("defaultLibrary") && (scope == "type" || scope == "function" || scope == "variable" || scope == "constant") {
		scope += ".builtin"
	}
	if syntax == scope || strings.HasPrefix(syntax, scope+".") {
		return "" // it is the same, or that in more detail
	}
	return scope
}

// named returns the tokens in a part of the text, where they are now.
func (d *Document) named(from, to int) []lsp.Token {
	var out []lsp.Token
	for _, u := range d.upkeep {
		if !u.have || len(u.tokens) == 0 {
			continue
		}
		old := from
		same := u.since.Empty()
		if !same {
			old = u.since.OldPos(from)
		}
		i, _ := slices.BinarySearchFunc(u.tokens, old, func(t lsp.Token, at int) int { return cmp.Or(cmp.Compare(t.To, at), -1) })
		for _, t := range u.tokens[i:] {
			if !same {
				a, b := u.since.MapPos(t.From, edit.After), u.since.MapPos(t.To, edit.Before)
				if a >= b {
					continue
				}
				// What is typed at the end of a word is more of it, and what else is
				// typed there is not.
				for wordByte(d.text.Byte(b-1)) && b < d.text.Len() && wordByte(d.text.Byte(b)) {
					b++
				}
				t.From, t.To = a, b
			}
			if t.From >= to {
				break
			}
			if t.To > from {
				t.From, t.To = max(t.From, from), min(t.To, to)
				out = append(out, t)
			}
		}
	}
	return out
}

func wordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

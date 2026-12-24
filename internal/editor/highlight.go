package editor

import (
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/worker"
)

// structure is what is known about the syntax of a document. Parsing happens
// on another goroutine, one parse at a time for each document, so what there
// is can be of a text from some edits ago. It is used all the same, moved to
// where things are now: colours that are a few milliseconds behind are not
// seen, while text that loses them at every key would be.
type structure struct {
	lang *syntax.Language // nil if it is not known
	// tree is the last one there was, or nil. If there is none to be had of the text as it is, the
	// colours of the one before are still better than none.
	tree *syntax.Tree
	// since is what has changed since the text that tree is of, and sinceAsked
	// since the one now being parsed.
	since, sinceAsked edit.ChangeSet
	asked             int // the version last given to the parser
	parsing           bool
	// result gets the tree that is being parsed, for a command that needs it at once.
	result chan *syntax.Tree
	// none is set if there is no tree to be had of the text as it is, and slow if that took long
	// to find out. Commands then do not wait for the next one.
	none, slow bool
}

// patience is how long a command waits for a tree that turns out not to be there before it does
// not do so again.
const patience = 2 * time.Second

func (s *structure) change(c edit.ChangeSet) {
	s.none = false
	if s.tree != nil {
		s.since = s.since.Compose(c)
	}
	if s.parsing {
		s.sinceAsked = s.sinceAsked.Compose(c)
	}
}

// unchanged returns the change that does nothing to a text of n bytes.
func unchanged(n int) edit.ChangeSet {
	c, err := edit.NewChangeSet(n)
	if err != nil {
		panic(err) // there is nothing in it to be wrong
	}
	return c
}

// parse has a document parsed, unless it is or is being.
func (e *Editor) parse(d *Document) {
	s := &d.syntax
	if s.lang == nil || s.parsing || s.asked == d.version {
		return
	}
	s.parsing, s.asked, s.sinceAsked = true, d.version, unchanged(d.text.Len())
	lang, t, tree, since, messages := s.lang, d.text, s.tree, s.since, e.messages
	result := make(chan *syntax.Tree, 1)
	s.result = result
	worker.Go(func() {
		var now *syntax.Tree
		began := time.Now()
		func() {
			defer func() { result <- now }() // a command can wait for it, also after a panic
			now = lang.Parse(t, tree, since)
		}()
		messages <- parsed{d, result, now, time.Since(began)}
	})
}

type parsed struct {
	doc    *Document
	result chan *syntax.Tree // tells one parse from another
	tree   *syntax.Tree
	took   time.Duration
}

func (p parsed) apply(e *Editor) {
	s := &p.doc.syntax
	if !s.parsing || s.result != p.result {
		return // it got another name since, and began anew even if the language is the same
	}
	s.parsing = false
	if s.tree == nil || !s.since.Empty() { // or a command could not wait for it
		s.parsed(p.tree, s.sinceAsked, p.took)
	}
	e.parse(p.doc) // if it has changed meanwhile
	e.startSyntaxFolds(p.doc)
}

// parsed takes the tree of a text that has changed since, or nil, and remembers whether finding out
// that there is none took long.
func (s *structure) parsed(tree *syntax.Tree, since edit.ChangeSet, took time.Duration) {
	s.none = tree == nil && since.Empty()
	s.slow = tree == nil && (s.slow || took > patience)
	if tree != nil || s.tree == nil {
		s.tree, s.since = tree, since
	}
}

// structure returns the tree of the text as it is now, or nil. Commands that
// depend on it cannot do with one that is behind, so it is parsed here and now
// if need be.
func (d *Document) structure() *syntax.Tree {
	s := &d.syntax
	if s.lang == nil || s.none {
		return nil
	}
	if s.tree != nil && s.since.Empty() {
		return s.tree
	}
	onItsWay := s.parsing && s.sinceAsked.Empty() // the one of this text
	if s.slow && !(onItsWay && len(s.result) > 0) {
		return nil
	}
	began := time.Now()
	var tree *syntax.Tree
	if onItsWay {
		tree = <-s.result
		s.result <- tree // for whoever is next
	} else {
		tree = s.lang.Parse(d.text, s.tree, s.since)
	}
	s.asked = d.version
	s.parsed(tree, unchanged(d.text.Len()), time.Since(began))
	return tree
}

// Language returns the name of the language, or "".
func (d *Document) Language() string {
	if d.syntax.lang == nil {
		return ""
	}
	return d.syntax.lang.Name
}

// Highlights returns what is in a part of the text, in the order to draw it:
// by its syntax, and over that what the language servers know of the names.
func (d *Document) Highlights(from, to int) []syntax.Span {
	if d.hex != nil {
		return d.hex.spans(d.text, from, to)
	}
	if d.quick != nil {
		return d.quick.spans(from, to)
	}
	if d.explorer != nil {
		return d.explorer.spans(from, to)
	}
	if d.swatches != nil {
		return d.swatchesIn(from, to)
	}
	spans := d.syntaxIn(from, to)
	named := d.named(from, to)
	if len(named) == 0 {
		return spans
	}
	// What the syntax takes each byte for, to see if a server knows better.
	scopes := make([]string, max(to-from, 0))
	for _, s := range spans {
		for i := s.From; i < s.To; i++ {
			scopes[i-from] = s.Scope
		}
	}
	for _, t := range named {
		if scope := tokenScope(t, scopes[t.From-from]); scope != "" {
			spans = append(spans, syntax.Span{From: t.From, To: t.To, Scope: scope})
		}
	}
	return spans
}

func (d *Document) syntaxIn(from, to int) []syntax.Span {
	s := &d.syntax
	if s.tree == nil {
		return nil
	}
	if s.since.Empty() {
		return s.tree.Spans(from, to)
	}
	old, oldTo := s.since.OldPos(from), s.since.OldPos(to)
	if oldTo-old > 4*(to-from)+(1<<16) {
		return nil // much was deleted here, and to look at all of that takes longer than to wait
	}
	spans := s.tree.Spans(old, oldTo)
	out := spans[:0]
	for _, sp := range spans {
		// What is typed at the end of a word is most likely more of it.
		sp.From = max(s.since.MapPos(sp.From, edit.After), from)
		sp.To = min(s.since.MapPos(sp.To, edit.After), to)
		if sp.From < sp.To {
			out = append(out, sp)
		}
	}
	return out
}

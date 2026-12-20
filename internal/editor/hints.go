package editor

import (
	"cmp"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/term"
)

// Hint is what a key does that can be typed next.
type Hint struct{ Keys, Doc string }

// Hints returns what can follow the keys that were typed so far of a command,
// and those keys. There are none if nothing was typed yet, or if the settings
// say so.
func (e *Editor) Hints() (typed string, hints []Hint) {
	if !e.options.KeyHints {
		return "", nil
	}
	var names []string
	for _, k := range e.pending {
		names = append(names, k.String())
	}
	typed = strings.Join(names, " ")
	switch {
	case e.onChar != nil:
		return typed, e.charHints
	case e.node != nil:
		return typed, e.node.hints(e.view.doc)
	}
	return "", nil
}

// hints returns what the keys of a node do, in the order they were bound.
// Keys that do the same share a hint, and those that can do nothing in the document
// have none.
func (n *keyNode) hints(d *Document) []Hint {
	var out []Hint
	at := map[*Command]int{}
	for _, k := range n.order {
		next := n.next[k]
		if next.command == nil {
			out = append(out, Hint{k.String(), cmp.Or(next.name, "more keys")})
			continue
		}
		if !d.offers(next.command.Name) {
			continue
		}
		if i, ok := at[next.command]; ok {
			out[i].Keys += ", " + k.String()
			continue
		}
		at[next.command] = len(out)
		out = append(out, Hint{k.String(), next.command.Doc})
	}
	return out
}

// add has a key lead to a new node, unless it leads somewhere already.
func (n *keyNode) add(k term.Key) *keyNode {
	if n.next[k] == nil {
		n.next[k] = &keyNode{}
		n.order = append(n.order, k)
	}
	return n.next[k]
}

// objectHints returns what can be selected inside and around, as far as the languages of
// the document have it.
func (d *Document) objectHints() []Hint {
	out := []Hint{{"w", "Word"}, {"W", "Word, with punctuation"}, {"p", "Paragraph"}}
	for _, k := range objectKinds {
		if d.hasObjects(k.name) {
			out = append(out, Hint{string(k.key), k.label})
		}
	}
	return append(out, Hint{"m", "Nearest pair"}, Hint{"( { \"", "This pair, or any other"})
}

func (e *Editor) markHints() []Hint {
	var names []rune
	for name := range e.marks {
		names = append(names, name)
	}
	slices.Sort(names)
	var out []Hint
	for _, name := range names {
		out = append(out, Hint{string(name), e.marks[name].String()})
	}
	return out
}

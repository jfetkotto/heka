package editor

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/worker"
)

// held is what a register has: what was copied to it, or the keys of a macro. One name
// can have both.
type held struct {
	name   rune
	values []string
	keys   []input // of the macro, if it is one
}

// How many bytes of a register are shown in one line, in the list and in the hints. Those
// only have to tell one from another, and cover the text that is being worked on.
const (
	maxListed = 200
	maxHinted = 30
)

// held returns what is in the registers, by name. The system clipboard is not asked, as
// that starts a program.
func (e *Editor) held() []held {
	var out []held
	for _, name := range slices.Sorted(maps.Keys(e.registers.values)) {
		if h := (held{name: name, values: e.registers.values[name]}); h.text() != "" {
			out = append(out, h)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(e.repeats.macros)) {
		if keys := e.repeats.macros[name]; len(keys) > 0 {
			out = append(out, held{name: name, keys: keys})
		}
	}
	slices.SortStableFunc(out, func(a, b held) int { return int(a.name - b.name) })
	return out
}

// asLines returns values as one text, each on lines of its own.
func asLines(values []string) string {
	var sb strings.Builder
	for i, v := range values {
		sb.WriteString(v)
		if i < len(values)-1 && !endsLine(v) {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// text returns all there is, with each value on lines of its own.
func (h held) text() string {
	var sb strings.Builder
	sb.WriteString(asLines(h.values))
	for _, in := range h.keys {
		switch {
		case in.pasted:
			sb.WriteString(in.paste)
		case in.accept != nil: // from the menu, which no key says
		case in.key.Text != "":
			sb.WriteString(in.key.Text)
		default:
			sb.WriteString("<" + in.key.Key.String() + ">")
		}
	}
	return sb.String()
}

// summary returns the first line that says something, or the words of it that fit in n
// bytes.
func (h held) summary(n int) string {
	s := strings.TrimSpace(h.text())
	if s == "" {
		return "(only space)"
	}
	s, _, _ = strings.Cut(s, "\n")
	s = strings.ReplaceAll(strings.TrimSpace(s), "\t", " ")
	if len(s) > n {
		cut := strings.ToValidUTF8(s[:n], "")
		if i := strings.LastIndexByte(cut, ' '); i > n/2 && s[len(cut)] != ' ' {
			cut = cut[:i] // not in the middle of a word, unless it is a long one
		}
		s = strings.TrimSpace(cut) + "…"
	}
	return s
}

// about says what the summary does not, or "".
func (h held) about() string {
	if h.keys != nil {
		return "macro"
	}
	if n := len(h.values); n > 1 {
		return fmt.Sprintf("%d selections", n)
	}
	if n := strings.Count(strings.TrimSuffix(h.text(), "\n"), "\n") + 1; n > 1 {
		return fmt.Sprintf("%d lines", n)
	}
	return ""
}

// hint says what there is in a few words.
func (h held) hint() string {
	if h.text() == "" {
		return "(empty)"
	}
	doc := h.summary(maxHinted)
	if about := h.about(); about != "" {
		doc = "(" + about + ") " + doc
	}
	return doc
}

// registerHints says what is in the registers while one is being chosen. What the
// clipboard has comes later, as a program has to be asked and " is not to wait for that.
func (e *Editor) registerHints(macros bool) []Hint {
	if !e.options.KeyHints || e.repeats.repeating || len(e.repeats.playing) > 0 {
		return nil // nobody is there to read them
	}
	out := []Hint{{string(clipboardRegister), "…"}}
	for _, h := range e.held() {
		if h.name == clipboardRegister && h.keys == nil || h.keys != nil && !macros {
			continue
		}
		out = append(out, Hint{string(h.name), h.hint()})
	}
	slices.SortStableFunc(out, func(a, b Hint) int { return strings.Compare(a.Keys, b.Keys) })
	at := slices.IndexFunc(out, func(h Hint) bool { return h.Keys == string(clipboardRegister) })

	if e.registers.copying != nil { // it still has what was there before
		out[at].Doc = held{name: clipboardRegister, values: e.registers.values[clipboardRegister]}.hint()
		return out
	}
	clip, send := e.registers.clip, e.sender(context.Background())
	worker.Go(func() {
		s, err := clip.Paste()
		send(clipboardRead{&out[at], s, err})
	})
	return out
}

// clipboardRead is what the clipboard has, for a hint. If that is not shown any more,
// filling it in does no harm.
type clipboardRead struct {
	hint *Hint
	text string
	err  error
}

func (c clipboardRead) apply(e *Editor) {
	if values, err := e.registers.pasted(c.text, c.err); err == nil { // or nobody knows what it has
		c.hint.Doc = held{name: clipboardRegister, values: values}.hint()
	}
}

// pickRegister lists the registers with all that they have. Choosing one pastes it, or
// plays it if it is a macro.
func (e *Editor) pickRegister() {
	list := slices.DeleteFunc(e.held(), func(h held) bool { return h.name == clipboardRegister && h.keys == nil })
	values, err := e.registers.read(clipboardRegister)
	defer func() { e.fail(err) }() // the others are there all the same
	if h := (held{name: clipboardRegister, values: values}); h.text() != "" {
		list = append(list, h)
		slices.SortStableFunc(list, func(a, b held) int { return int(a.name - b.name) })
	}
	if len(list) == 0 {
		e.miss("the registers are empty")
		return
	}
	p := &Picker{Title: "Registers", again: e.pickRegister}
	docs := make([]*Document, len(list))
	for _, h := range list {
		p.items = append(p.items, string(h.name)+"  "+h.summary(maxListed))
		p.details = append(p.details, h.about())
	}
	p.source = func(item int) (*Document, string) {
		if docs[item] == nil {
			docs[item] = fixedDocument("register "+string(list[item].name), "", list[item].text())
		}
		return docs[item], ""
	}
	p.accept = func(item int, _ openAs) error {
		h := list[item]
		if h.keys != nil {
			e.registers.chosen = h.name
			e.replayMacro()
			return nil
		}
		e.paste(h.values, pasteAfter)
		return nil
	}
	e.openPicker(p)
}

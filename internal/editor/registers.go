package editor

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// held is what a register has: what was copied to it, or the keys of a macro. One name
// can have both.
type held struct {
	name   rune
	values []string
	keys   []input // of the macro, if it is one
}

// How many bytes of a register are shown in one line, in the list and in the hints. Those
// cover the text that is being worked on.
const (
	maxListed = 200
	maxHinted = 60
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

// text returns all there is, with each value on lines of its own.
func (h held) text() string {
	var sb strings.Builder
	for i, v := range h.values {
		sb.WriteString(v)
		if i < len(h.values)-1 && !endsLine(v) {
			sb.WriteByte('\n')
		}
	}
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

// summary returns the first line that says something, or up to n bytes of it.
func (h held) summary(n int) string {
	s := strings.TrimSpace(h.text())
	if s == "" {
		return "(only space)"
	}
	s, _, _ = strings.Cut(s, "\n")
	s = strings.ReplaceAll(strings.TrimSpace(s), "\t", " ")
	if len(s) > n {
		s = strings.ToValidUTF8(s[:n], "") + "…"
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

// registerHints says what is in the registers while one is being chosen. The clipboard is
// only named: it may have changed since heka last wrote to it, reading it for every " would
// be slow, and it can have a password that nobody asked to see.
func (e *Editor) registerHints(macros bool) []Hint {
	if !e.options.KeyHints || e.repeats.repeating || len(e.repeats.playing) > 0 {
		return nil // nobody is there to read them
	}
	out := []Hint{{string(clipboardRegister), "the system clipboard"}}
	for _, h := range e.held() {
		if h.name == clipboardRegister && h.keys == nil || h.keys != nil && !macros {
			continue
		}
		doc := h.summary(maxHinted)
		if about := h.about(); about != "" {
			doc = "(" + about + ") " + doc
		}
		out = append(out, Hint{string(h.name), doc})
	}
	slices.SortStableFunc(out, func(a, b Hint) int { return strings.Compare(a.Keys, b.Keys) })
	return out
}

// pickRegister lists the registers with all that they have. Choosing one pastes it, or
// plays it if it is a macro.
func (e *Editor) pickRegister() {
	list := slices.DeleteFunc(e.held(), func(h held) bool { return h.name == clipboardRegister && h.keys == nil })
	if h := (held{name: clipboardRegister, values: e.registers.read(clipboardRegister)}); h.text() != "" {
		list = append(list, h)
		slices.SortStableFunc(list, func(a, b held) int { return int(a.name - b.name) })
	}
	if len(list) == 0 {
		e.say("the registers are empty")
		return
	}
	p := &Picker{Title: "Registers"}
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

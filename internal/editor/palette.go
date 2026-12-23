package editor

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// run does what a command does.
func (e *Editor) run(c *Command) {
	if e.view.doc.hex != nil && notInHex[c.Name] {
		e.fail(errInHex)
		return
	}
	if e.view.isQuicklist() && strings.HasPrefix(c.Name, "delete_selection") {
		e.dropQuick()
		return
	}
	e.repeats.skip = e.repeats.skip || notRepeated[c.Name] || strings.HasPrefix(c.Name, "explorer")
	if isJump(c.Name) {
		e.jump(func() { c.run(e) })
	} else {
		c.run(e)
	}
	if e.mode == Insert && e.view.doc.fixed {
		// Whatever is typed would be refused, letter by letter.
		e.mode = Normal
		e.fail(e.view.whyFixed())
	}
	e.typedWord = false
}

// isJump reports whether a command goes to somewhere that one can want to go
// back from.
func isJump(name string) bool {
	switch name {
	case "goto_line", "goto_file_start", "goto_last_line", "goto_last_position", "goto_first_diagnostic", "goto_last_diagnostic", "match_brackets", "search_next", "search_prev":
		return true
	}
	return strings.HasPrefix(name, "goto_next_") || strings.HasPrefix(name, "goto_prev_")
}

// sequences adds what keys lead to each command in a node, as they are typed
// after prefix.
func (n *keyNode) sequences(prefix string, to map[string][]string) {
	if n.command != nil {
		to[n.command.Name] = append(to[n.command.Name], strings.TrimSpace(prefix))
	}
	for k, next := range n.next {
		next.sequences(prefix+" "+k.String(), to)
	}
}

// promptTyped asks for a command that is there in part.
func (e *Editor) promptTyped(line string) {
	e.promptCommand()
	e.prompt.set(e, line, len(line))
}

// pickCommand has a command chosen, and runs it. It has those of the : prompt
// too, as whoever looks for one need not know which kind it is. Those that can do
// nothing in this document are there as well: this is also where to look up what heka can do.
func (e *Editor) pickCommand() {
	normal, insert := map[string][]string{}, map[string][]string{}
	e.keymap[Normal].sequences("", normal)
	e.keymap[Insert].sequences("", insert)

	p := &Picker{Title: "Commands"}
	var runs []func() error
	width := 0
	for _, c := range commandList {
		width = max(width, utf8.RuneCountInString(c.Name))
	}
	// What a command does is part of the item, so as to be searched too.
	add := func(name, doc, detail string, run func() error) {
		p.items = append(p.items, fmt.Sprintf("%-*s  %s", width, name, doc))
		p.details = append(p.details, detail)
		runs = append(runs, run)
	}
	list := slices.Clone(commandList)
	slices.SortFunc(list, func(a, b Command) int { return cmp.Compare(a.Name, b.Name) })
	for _, c := range list {
		keys := normal[c.Name]
		if c.Name == "command_palette" || len(keys) == 0 && len(insert[c.Name]) > 0 {
			continue // it is open, or the command is for typing text
		}
		slices.SortFunc(keys, func(a, b string) int {
			return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b))
		})
		for k, name := range explorerKeys {
			if name == c.Name && len(k) == 1 || name == c.Name && strings.HasPrefix(k, "C-") {
				keys = append(keys, k)
			}
		}
		const enough = 2 // there are more for some, but only as variations
		add(c.Name, c.Doc+needs(c.Name), strings.Join(keys[:min(len(keys), enough)], ", "), func() error {
			e.run(commands[c.Name])
			return nil
		})
	}
	typed := slices.Clone(typedCommands)
	slices.SortFunc(typed, func(a, b typedCommand) int { return cmp.Compare(a.names[0], b.names[0]) })
	for _, c := range typed {
		var short []string
		for _, n := range c.names[1:] {
			short = append(short, ":"+n)
		}
		add(":"+c.names[0], c.doc+needs(":"+c.names[0]), strings.Join(short, ", "), func() error {
			e.repeats.skip = true
			if c.names[0] == "open" || takesTheme(c.names[0]) {
				e.promptTyped(c.names[0] + " ") // there is more to say
				return nil
			}
			return c.run(e, "", false)
		})
	}
	p.accept = func(item int, _ openAs) error { return runs[item]() }
	e.openPicker(p)
}

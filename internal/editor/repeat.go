package editor

import (
	"errors"
	"fmt"
	"slices"

	"github.com/jfetkotto/heka/internal/term"
)

// Macros and the repeat of the last change both play back what was typed. So
// whatever a key can do can be repeated, without every command having to say
// how.

// input is a key, or text that was pasted.
type input struct {
	key    term.KeyEvent
	paste  string
	pasted bool
	accept *accepted // what was chosen from the menu, or nil
}

type repeats struct {
	macros    map[rune][]input
	recording rune // the register that a macro is recorded to, or 0
	recorded  []input

	// current is what was typed since the editor last waited for a command,
	// when the document was at a version. If that changes it, it becomes
	// last.
	current []input
	doc     *Document
	version int
	last    []input
	// same is set if it made a change that left the text as it is. To repeat it can do more.
	same bool
	// skip is set if what is being done is not to be repeated.
	skip bool

	playing   []rune // the macros being played, the inner ones last
	repeating bool
	left      int // how many more inputs can be played for the key that was typed
	added     int // how many bytes were put in for that key
}

const macroRegister = '@'

// maxPlayed is how much can be played for one key, so that a count that was
// mistyped does not stop the editor for good.
const maxPlayed = 200_000

// notRepeated are the commands that change a document, but not with an edit
// that one would make again elsewhere.
var notRepeated = map[string]bool{
	"rename_symbol": true, "code_action": true, "undo": true, "redo": true, "earlier": true, "later": true, "command_mode": true,
	"file_picker": true, "file_picker_in_current_directory": true, "buffer_picker": true, "recent_files": true, "undo_picker": true, "global_search": true, "jump_picker": true, "mark_picker": true, "register_picker": true, "quicklist": true, "last_picker": true, "todo_picker": true, "session_picker": true, "shell_pipe": true, "shell_command": true,
	"diagnostics_picker": true, "workspace_diagnostics_picker": true, "symbol_picker": true, "workspace_symbol_picker": true,
	"goto_file": true, "goto_hint": true, "callers": true, "calls": true, "supertypes": true, "subtypes": true,
	"changes_picker": true, "commit": true, "blame_line": true, "file_history": true, "diff_view": true, "merge_view": true,
	"repeat_change": true, "replay_macro": true, "record_macro": true,
}

// HandleKey does what a key does.
func (e *Editor) HandleKey(k term.KeyEvent) { e.handle(input{key: k}) }

// HandlePaste takes text pasted through the terminal, which is never a
// command.
func (e *Editor) HandlePaste(s string) { e.handle(input{paste: s, pasted: true}) }

func (e *Editor) handle(in input) {
	e.inputs++
	e.repeats.left, e.repeats.added = maxPlayed, 0
	if !in.pasted && in.accept == nil {
		a, done := e.menuKey(in.key)
		if a != nil {
			e.handle(input{accept: a})
		}
		if done {
			return
		}
	}
	d, version := e.view.doc, e.view.doc.version
	defer func() { e.typedAhead(in, d, version) }()
	if e.repeats.recording != 0 {
		e.repeats.recorded = append(e.repeats.recorded, in)
	}
	e.do(in)
}

// idle reports whether the next key starts a command.
func (e *Editor) idle() bool {
	return e.mode != Insert && e.prompt == nil && e.picker == nil && e.onChar == nil && e.node == nil && e.count == 0 && e.registers.chosen == 0
}

// do does what an input does, and remembers it if it makes a change.
func (e *Editor) do(in input) {
	r := &e.repeats
	if r.repeating {
		e.take(in)
		return
	}
	if e.idle() {
		r.current, r.doc, r.version, r.same, r.skip = nil, e.view.doc, e.view.doc.version, false, false
	}
	r.current = append(r.current, in)
	e.take(in)
	if e.idle() && !r.skip && r.doc == e.view.doc && (r.version != r.doc.version || r.same) {
		r.last = r.current
	}
}

func (e *Editor) take(in input) {
	if in.accept != nil {
		if e.mode == Insert {
			e.accept(in.accept)
			e.settle()
		}
	} else if in.pasted {
		e.pasted(in.paste)
	} else {
		e.key(in.key)
	}
}

// play does what was typed n times over. It stops at the first error, and where something is
// not found, as what comes after that was not meant for where things then are.
func (e *Editor) play(inputs []input, n int) {
	r := &e.repeats
	// The command that asked for this is done as far as keys are concerned.
	e.node, e.pending, e.count = nil, nil, 0
	for range n {
		for _, in := range inputs {
			switch r.left--; {
			case r.left < 0:
				e.fail(fmt.Errorf("stopped after %d keys", maxPlayed))
			case r.added > maxAdded:
				e.fail(fmt.Errorf("stopped after more than %d MB were added", maxAdded>>20))
			default:
				e.do(in)
			}
			if e.statusErr || e.missed {
				return
			}
		}
	}
}

// repeatChange makes the last change again, at what is selected now.
func (e *Editor) repeatChange() {
	r := &e.repeats
	if len(r.last) == 0 {
		e.miss("there is no change to repeat")
		return
	}
	r.repeating = true
	defer func() { r.repeating = false }()
	e.play(r.last, e.times())
}

// recordMacro starts or ends recording what is typed.
func (e *Editor) recordMacro() {
	r := &e.repeats
	name := e.registers.chosen
	e.registers.chosen = 0
	switch {
	case len(r.playing) > 0:
		e.fail(errors.New("a macro cannot record another"))
	case r.recording == 0:
		if name == 0 {
			name = macroRegister
		}
		r.recording, r.recorded = name, nil
		e.say("recording to register %c", name)
	default:
		// The command that ended it is not a part of it. With a register or a count that is more
		// than one key.
		r.macros[r.recording] = slices.Clone(r.recorded[:max(len(r.recorded)-len(r.current), 0)])
		e.say("recorded to register %c", r.recording)
		r.recording, r.recorded = 0, nil
	}
}

// replayMacro types what was recorded.
func (e *Editor) replayMacro() {
	r := &e.repeats
	name := e.registers.chosen
	e.registers.chosen = 0
	if name == 0 {
		name = macroRegister
	}
	switch {
	case slices.Contains(r.playing, name):
		e.fail(errors.New("a macro cannot replay itself"))
		return
	case len(r.macros[name]) == 0:
		e.miss("there is no macro in register %c", name)
		return
	}
	r.playing = append(r.playing, name)
	defer func() { r.playing = r.playing[:len(r.playing)-1] }()
	e.play(r.macros[name], e.times())
}

// Recording returns the register that a macro is being recorded to, or 0.
func (e *Editor) Recording() rune { return e.repeats.recording }

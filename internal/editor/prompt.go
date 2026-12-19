package editor

import (
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// Prompt is a line to type in, at the bottom of the screen.
type Prompt struct {
	Label string
	line  string
	at    int // the byte offset of the cursor

	changed func(line string) // called at every change, or nil
	done    func(line string) // called with enter
	cancel  func()            // called when it is left without, or nil

	// back is how far up its history this is, and typed what was there
	// before going up.
	back  int
	typed string
}

// Line returns what has been typed, and the offset of the cursor in it.
func (p *Prompt) Line() (line string, cursor int) { return p.line, p.at }

func (p *Prompt) set(e *Editor, line string, at int) {
	p.line, p.at = line, at
	if p.changed != nil {
		p.changed(line)
	}
}

func (p *Prompt) insert(e *Editor, s string) {
	p.set(e, p.line[:p.at]+s+p.line[p.at:], p.at+len(s))
}

// key does what a key does in a prompt.
func (p *Prompt) key(e *Editor, k term.KeyEvent) {
	line := text.New(p.line)
	// cut removes the text between two offsets.
	cut := func(a, b int) { p.set(e, p.line[:a]+p.line[b:], a) }
	switch k.String() {
	case "esc", "C-c":
		e.prompt = nil
		if p.cancel != nil {
			p.cancel()
		}
	case "ret":
		e.prompt = nil
		if h := e.histories[p.Label]; p.line != "" && (len(h) == 0 || h[len(h)-1] != p.line) {
			e.histories[p.Label] = append(h, p.line)
		}
		p.done(p.line)
	case "backspace", "C-h":
		if p.line == "" {
			p.key(e, term.KeyEvent{Key: term.Key{Code: term.KeyEscape}})
			return
		}
		cut(line.PrevGrapheme(p.at), p.at)
	case "del", "C-d":
		a, b := p.at, line.NextGrapheme(p.at)
		cut(a, b)
	case "left", "C-b":
		p.at = line.PrevGrapheme(p.at)
	case "right", "C-f":
		p.at = line.NextGrapheme(p.at)
	case "home", "C-a":
		p.at = 0
	case "end", "C-e":
		p.at = len(p.line)
	case "C-w", "A-backspace":
		cut(wordStart(p.line, p.at), p.at)
	case "C-u":
		cut(0, p.at)
	case "C-k":
		cut(p.at, len(p.line))
		p.at = len(p.line)
	case "up", "C-p":
		p.recall(e, 1)
	case "down", "C-n":
		p.recall(e, -1)
	default:
		if k.Text != "" {
			p.insert(e, k.Text)
		}
	}
}

// recall goes up or down what was entered before.
func (p *Prompt) recall(e *Editor, by int) {
	h := e.histories[p.Label]
	to := p.back + by
	if to < 0 || to > len(h) {
		return
	}
	if p.back == 0 {
		p.typed = p.line
	}
	p.back = to
	line := p.typed
	if to > 0 {
		line = h[len(h)-to]
	}
	p.set(e, line, len(line))
}

// wordStart returns the offset of the start of the word before at, skipping
// the spaces between them.
func wordStart(s string, at int) int {
	class := space
	for at > 0 {
		c, n := utf8.DecodeLastRuneInString(s[:at])
		got := classify(c)
		if class != space && got != class {
			break
		}
		class = got
		at -= n
	}
	return at
}

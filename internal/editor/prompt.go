package editor

import (
	"strings"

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
	before  *beforePrompt     // what those go back to, or nil

	// back is how far up its history this is, and typed what was there
	// before going up.
	back  int
	typed string

	// complete returns what the line could go on as, each to replace what is
	// there from an offset on. It can be nil.
	complete func(line string) (from int, items []string)
	items    []string
	about    func(item string) string       // says more about one that the line starts with, or is nil
	aboutArg func(line, item string) string // the same for one that comes later in a line
	from     int
	chosen   int    // of the items, counting from 1, or 0
	stem     string // the line before one was chosen
}

// Line returns what has been typed, and the offset of the cursor in it.
func (p *Prompt) Line() (line string, cursor int) { return p.line, p.at }

// Menu returns what the line could go on as, with what there is to say about each, and
// which of them is chosen, or -1.
func (p *Prompt) Menu() (items []string, chosen int) {
	about := p.about
	if p.from > 0 && p.aboutArg != nil {
		about = func(item string) string { return p.aboutArg(p.line, item) }
	}
	if about == nil || p.from > 0 && p.aboutArg == nil {
		return p.items, p.chosen - 1
	}
	for _, it := range p.items {
		if about := about(it); about != "" {
			it += "  " + about
		}
		items = append(items, it)
	}
	return items, p.chosen - 1
}

// refresh finds anew what the line could go on as.
func (p *Prompt) refresh() {
	p.items, p.chosen, p.stem = nil, 0, p.line
	if p.complete != nil {
		p.from, p.items = p.complete(p.line)
	}
}

// choose goes through the items, and past the last back to what was typed.
func (p *Prompt) choose(by int) {
	if len(p.items) == 0 {
		return
	}
	n := len(p.items) + 1
	p.chosen = (p.chosen + by + n) % n
	line := p.stem
	if p.chosen > 0 {
		line = p.stem[:p.from] + p.items[p.chosen-1]
	}
	p.put(line, len(line))
	if len(p.items) == 1 && strings.HasSuffix(line, "/") {
		p.refresh() // there is no other, so on to what is in it
	}
}

func (p *Prompt) set(e *Editor, line string, at int) {
	p.put(line, at)
	p.refresh()
}

func (p *Prompt) put(line string, at int) {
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
	case "tab":
		p.choose(1)
	case "S-tab":
		p.choose(-1)
	case "up", "C-p":
		p.recall(e, 1)
	case "down", "C-n":
		p.recall(e, -1)
	default:
		if k.Text == "/" && p.chosen > 0 && strings.HasSuffix(p.line, "/") {
			p.refresh() // into the directory, whose name has it already
			return
		}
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
	t := text.New(s)
	class, back := space, t.Back()
	for at > 0 {
		from := back.Prev(at)
		got := classAt(t, from, false)
		if class != space && got != class {
			break
		}
		class, at = got, from
	}
	return at
}

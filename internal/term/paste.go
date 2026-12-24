package term

import (
	"bytes"
	"strconv"
	"strings"
	"sync"
)

// What the terminal puts around text that is pasted.
const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

// escapeKey is the escape key as newer terminals send it, which nothing else begins with.
const escapeKey = "\x1b[27u"

// pastes takes what is pasted out of what the terminal sends. ultraviolet looks for keys in all
// that it reads: an escape sequence in a paste that does not end would take the mark at the end
// with it, and all that is typed from then on would belong to the paste. It gets a number in
// place of the text, for that to come in its turn among the keys.
type pastes struct {
	out  []byte // what ultraviolet has yet to read
	mark int    // how much of the mark at the start has come, which is not in out
	late int    // how much of it had come when settle took that for a key
	open bool   // whether a paste has begun and not ended
	text []byte // what has come of it

	mu    sync.Mutex // for what is next, as the events are for another goroutine
	last  int
	taken map[string]PasteEvent // by number
}

// take goes through what was read. That can end anywhere, also within a mark.
func (p *pastes) take(b []byte) {
	if rest, ok := bytes.CutPrefix(b, []byte(pasteStart[p.late:])); ok && p.late > 0 {
		b, p.open = rest, true
	}
	p.late = 0
	for _, c := range b {
		switch {
		case p.open:
			p.text = append(p.text, c)
			if c == '~' && bytes.HasSuffix(p.text, []byte(pasteEnd)) {
				p.add(string(p.text[:len(p.text)-len(pasteEnd)]))
				p.text, p.open = nil, false
			}
		case c == pasteStart[p.mark]:
			if p.mark++; p.mark == len(pasteStart) {
				p.mark, p.open = 0, true
			}
		default:
			if p.mark == 1 && c == pasteStart[0] {
				p.escaped()
			}
			p.out = append(p.out, pasteStart[:p.mark]...)
			if p.mark = 0; c == pasteStart[0] {
				p.mark = 1
			} else {
				p.out = append(p.out, c)
			}
		}
	}
}

// unsure reports whether what came last can be a key as well as the start of a mark: an escape,
// or one with a bracket, which is that with alt.
func (p *pastes) unsure() bool { return p.mark == 1 || p.mark == 2 }

// settle takes what is unsure for a key, as nothing came after it. ultraviolet gets it in a form
// that can be nothing else, or it would wait as well.
func (p *pastes) settle() {
	if p.mark == 1 {
		p.escaped()
	}
	p.out = append(p.out, [...]string{1: escapeKey, 2: "\x1b[91;3u"}[p.mark]...)
	p.mark, p.late = 0, p.mark
}

// escaped is for an escape after another one, where a third or nothing comes next. Then the first
// was typed, as when the key is held down. ultraviolet would take the two for one key with alt,
// which some terminals begin with an escape as well: alt-up is one before what up is.
func (p *pastes) escaped() {
	if before, ok := bytes.CutSuffix(p.out, []byte("\x1b")); ok {
		p.out = append(before, escapeKey...)
	}
}

// add puts a number in the place of a paste.
func (p *pastes) add(text string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.taken == nil {
		p.taken = map[string]PasteEvent{}
	}
	p.last++
	number := strconv.Itoa(p.last)
	p.taken[number] = PasteEvent(strings.ToValidUTF8(newlines.Replace(text), "\ufffd"))
	p.out = append(p.out, pasteStart+number+pasteEnd...)
}

// event returns the paste that a number stands for. ok is false if there is none, as for a mark
// at the end that had none at the start.
func (p *pastes) event(number string) (ev PasteEvent, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ev, ok = p.taken[number]
	delete(p.taken, number)
	return ev, ok
}

// restart gives up what has only come in part. It is for when the terminal was somebody else's,
// who has read what followed.
func (p *pastes) restart() {
	p.out, p.text, p.open, p.mark, p.late = nil, nil, false, 0, 0
}

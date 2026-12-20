package editor

import (
	"unicode"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
)

// Label is what to type to go to a word that is in sight. It is shown over the
// beginning of the word.
type Label struct {
	Line, Column int // the display column in the line
	Keys         string
	word         edit.Range
}

const labelLetters = "abcdefghijklmnopqrstuvwxyz"

// Labels returns the labels to show in the view that keys go to.
func (e *Editor) Labels() []Label { return e.labels }

// gotoWord gives every word in sight two letters, and goes to the one whose
// are typed.
func (e *Editor) gotoWord() {
	words := e.wordsInSight()
	if len(words) == 0 {
		e.say("there is no other word in sight")
		return
	}
	for i := range words {
		n := len(labelLetters)
		words[i].Keys = string([]byte{labelLetters[i/n], labelLetters[i%n]})
	}
	e.labels = words
	e.onChar = func(first rune) {
		var left []Label
		for _, l := range words {
			if rune(l.Keys[0]) == unicode.ToLower(first) {
				left = append(left, l)
			}
		}
		if len(left) == 0 {
			return
		}
		e.labels = left
		e.onChar = func(second rune) {
			for _, l := range left {
				if rune(l.Keys[1]) == unicode.ToLower(second) {
					e.jump(func() { e.selectWord(l.word) })
				}
			}
		}
	}
}

// selectWord selects a word, or in select mode all from the selection up to
// the end of it that is further away.
func (e *Editor) selectWord(word edit.Range) {
	if e.mode == Select {
		if r := e.view.sel.Primary(); word.From() >= r.From() {
			word = edit.Range{Anchor: r.From(), Head: max(word.To(), r.From())}
		} else {
			word = edit.Range{Anchor: r.To(), Head: word.From()}
		}
	}
	e.setSelection(e.view, edit.Select(0, word))
}

// wordsInSight returns the words in the view but for the one the cursor is in,
// the nearest first: turn by turn one after the cursor and one before it. Words
// of one character have no room for a label.
func (e *Editor) wordsInSight() []Label {
	v := e.view
	t, cursor := v.doc.text, e.cursor(v)
	var before, after []Label
	for row := range v.height {
		if v.Filler(row) {
			continue
		}
		line := v.LineAt(row)
		if line >= t.Lines() {
			break
		}
		col, start, startCol, chars := 0, -1, 0, 0
		end := t.LineEnd(line)
		hints, shift := v.doc.lineHints(line), 0 // which take up columns too
		for at := t.LineStart(line); ; {
			inWord := false
			next := at
			for ; len(hints) > 0 && hints[0].At <= at; hints = hints[1:] {
				shift += hints[0].Width
			}
			if at < end && col+shift < v.left+v.width {
				next = t.NextGrapheme(at)
				c, _ := utf8.DecodeRuneInString(t.Text(at, next))
				inWord = classify(c) == wordChar
			}
			switch {
			case inWord && start < 0:
				start, startCol, chars = at, col+shift, 1
			case inWord:
				chars++
			case start >= 0:
				l := Label{Line: line, Column: startCol, word: edit.Range{Anchor: start, Head: at}}
				switch {
				case chars < 2 || startCol < v.left || startCol+2 > v.left+v.width:
				case start > cursor:
					after = append(after, l)
				case at <= cursor:
					before = append(before, l)
				}
				start = -1
			}
			if next == at {
				break
			}
			col += CellWidth(t.Text(at, next), col)
			at = next
		}
	}
	var out []Label
	for i := 0; i < max(len(before), len(after)); i++ {
		if i < len(after) {
			out = append(out, after[i])
		}
		if i < len(before) {
			out = append(out, before[len(before)-1-i])
		}
	}
	return out[:min(len(out), len(labelLetters)*len(labelLetters))]
}

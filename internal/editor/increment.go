package editor

import (
	"math/big"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// numbers matches numbers as programming languages write them. Each group is
// the digits of one base. What comes before those stays as it is, such as the
// 8'h of SystemVerilog.
var numbers = regexp.MustCompile(`0[xX]([0-9a-fA-F_]+)|0[bB]([01_]+)|0[oO]([0-7_]+)` +
	`|[0-9]*'[sS]?[hH]([0-9a-fA-F_]+)|[0-9]*'[sS]?[bB]([01_]+)|[0-9]*'[sS]?[oO]([0-7_]+)|[0-9]*'[sS]?[dD]([0-9_]+)` +
	`|([0-9][0-9_]*)`)

// numberBases has the base of each group. Only the last can have a sign: where the base is
// written the digits are bits, and a minus before them is not a part of the number.
var numberBases = []int{16, 2, 8, 16, 2, 8, 10, 10}

// increment has the word that each cursor is on give way to another of its list. If there is none
// it adds to the number that is there, or to the first one after it on the line.
func (e *Editor) increment(by int) {
	t := e.view.doc.text
	found := false
	var changes []edit.Change
	// The line of the last cursor and the numbers in it. Several can be on a long one.
	line, s := -1, ""
	var all [][]int
	for _, r := range e.view.sel.Ranges() {
		cur := r.Cursor(t)
		if on := t.Line(cur); on != line {
			line, s = on, t.Text(t.LineStart(on), t.LineEnd(on))
			all = numbers.FindAllStringSubmatchIndex(s, -1)
		}
		start := t.LineStart(line)
		if c, ok := otherWord(e.options.ToggleWords, s, cur-start, by); ok {
			changes = append(changes, edit.Change{From: start + c.From, To: start + c.To, Text: c.Text})
			found = true
			continue
		}
		i := sort.Search(len(all), func(i int) bool { return start+all[i][1] > cur })
		if i == len(all) {
			continue
		}
		m := all[i]
		from, to, base, signed := 0, 0, 0, false
		for i, b := range numberBases {
			if m[2*i+2] >= 0 {
				from, to, base, signed = m[2*i+2], m[2*i+3], b, i == len(numberBases)-1
			}
		}
		if signed && from > 0 && s[from-1] == '-' {
			// After a word or a bracket it is a minus, not a sign.
			if before, _ := utf8.DecodeLastRuneInString(s[:from-1]); classify(before) != wordChar && before != ')' && before != ']' {
				from--
			}
		}
		if out, ok := addTo(s[from:to], base, by, signed); ok {
			changes = append(changes, edit.Change{From: start + from, To: start + to, Text: out})
		}
		found = true
	}
	if !found {
		e.miss("there is no number here, nor a word to toggle")
		return
	}
	changes = withoutOverlap(changes)
	c, err := edit.NewChangeSet(t.Len(), changes...)
	if err != nil {
		e.fail(err)
		return
	}
	e.apply(c, stayInside(t, e.view.sel, changes))
	e.mode = Normal
}

// stayInside returns a selection after changes that are in order, as Map does. But what is inside
// of one that is replaced stays at the same character of that, or at the last one, and does not go
// behind it: the next key is then for the same number.
func stayInside(t text.Rope, sel edit.Selection, changes []edit.Change) edit.Selection {
	moved := make([]int, len(changes)+1) // how far what is before each has moved it
	for i, c := range changes {
		moved[i+1] = moved[i] + len(c.Text) - (c.To - c.From)
	}
	now := func(off int, end bool) int {
		i := sort.Search(len(changes), func(i int) bool { return changes[i].To > off })
		if i == len(changes) || off <= changes[i].From {
			return off + moved[i]
		}
		with, at := text.New(changes[i].Text), 0
		for p := changes[i].From; p < off; p = t.NextGrapheme(p) {
			at = with.NextGrapheme(at)
		}
		if at == with.Len() && !end {
			at = with.PrevGrapheme(at)
		}
		return changes[i].From + moved[i] + at
	}
	return sel.Transform(func(r edit.Range) edit.Range {
		from := now(r.From(), false)
		return directed(edit.Range{Anchor: from, Head: max(from, now(r.To(), true))}, r)
	})
}

// addTo adds to a number and keeps how it is written: leading zeros, where
// the underscores are and the case of the letters.
func addTo(s string, base, by int, signed bool) (string, bool) {
	n, ok := new(big.Int).SetString(strings.ReplaceAll(s, "_", ""), base)
	if !ok {
		return "", false
	}
	n.Add(n, big.NewInt(int64(by)))
	if !signed && n.Sign() < 0 {
		return "", false
	}
	digits := new(big.Int).Abs(n).Text(base)
	if strings.ToLower(s) != s {
		digits = strings.ToUpper(digits)
	}
	old := strings.TrimPrefix(s, "-")

	// From the back, as that is where the underscores count from.
	var out []byte
	i := len(digits) - 1
	padded := strings.HasPrefix(old, "0") || base != 10
	for k := len(old) - 1; k >= 0; k-- {
		switch {
		case old[k] == '_':
			if i >= 0 || padded {
				out = append(out, '_')
			}
		case i >= 0:
			out = append(out, digits[i])
			i--
		case padded:
			out = append(out, '0')
		}
	}
	for ; i >= 0; i-- {
		out = append(out, digits[i])
	}
	if n.Sign() < 0 {
		out = append(out, '-')
	}
	for a, b := 0, len(out)-1; a < b; a, b = a+1, b-1 {
		out[a], out[b] = out[b], out[a]
	}
	return string(out), true
}

package editor

import (
	"math/big"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
)

// numbers matches numbers as programming languages write them. Each group is
// the digits of one base. What comes before those stays as it is, such as the
// 8'h of SystemVerilog.
var numbers = regexp.MustCompile(`0[xX]([0-9a-fA-F_]+)|0[bB]([01_]+)|0[oO]([0-7_]+)` +
	`|[0-9]*'[sS]?[hH]([0-9a-fA-F_]+)|[0-9]*'[sS]?[bB]([01_]+)|[0-9]*'[sS]?[oO]([0-7_]+)|[0-9]*'[sS]?[dD]([0-9_]+)` +
	`|(-?[0-9][0-9_]*)`)

var numberBases = []int{16, 2, 8, 16, 2, 8, 10, 10}

// increment has the word that each cursor is on give way to another of its list. If there is none
// it adds to the number that is there, or to the first one after it on the line.
func (e *Editor) increment(by int) {
	t := e.view.doc.text
	found := false
	var changes []edit.Change
	for _, r := range e.view.sel.Ranges() {
		cur := r.Cursor(t)
		line := t.Line(cur)
		start := t.LineStart(line)
		s := t.Text(start, t.LineEnd(line))
		if c, ok := otherWord(e.options.ToggleWords, s, cur-start, by); ok {
			changes = append(changes, edit.Change{From: start + c.From, To: start + c.To, Text: c.Text})
			found = true
			continue
		}
		for _, m := range numbers.FindAllStringSubmatchIndex(s, -1) {
			if start+m[1] <= cur {
				continue
			}
			from, to, base := 0, 0, 0
			for i, b := range numberBases {
				if m[2*i+2] >= 0 {
					from, to, base = m[2*i+2], m[2*i+3], b
				}
			}
			if s[from] == '-' {
				// After a word or a bracket it is a minus, not a sign.
				if before, _ := utf8.DecodeLastRuneInString(s[:from]); classify(before) == wordChar || before == ')' || before == ']' {
					from++
				}
			}
			// Bases other than 10 are for bits, which have no sign.
			if out, ok := addTo(s[from:to], base, by, base != 10); ok {
				changes = append(changes, edit.Change{From: start + from, To: start + to, Text: out})
			}
			found = true
			break
		}
	}
	if !found {
		e.say("there is no number here, nor a word to toggle")
		return
	}
	e.changeLines(withoutOverlap(changes))
	e.mode = Normal
}

// addTo adds to a number and keeps how it is written: leading zeros, where
// the underscores are and the case of the letters.
func addTo(s string, base, by int, unsigned bool) (string, bool) {
	n, ok := new(big.Int).SetString(strings.ReplaceAll(s, "_", ""), base)
	if !ok {
		return "", false
	}
	n.Add(n, big.NewInt(int64(by)))
	if unsigned && n.Sign() < 0 {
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
	padded := strings.HasPrefix(old, "0") || unsigned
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

package hexdump

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// Pattern is some bytes to look for, or several such with | between them. A dot stands for
// any digit.
type Pattern struct{ any [][]masked }

// masked is a byte of which not all has to be known.
type masked struct{ val, mask byte }

// Pattern reads what is to be looked for as it is shown: in little-endian groups each word
// is a number. A word with half a byte at its end goes for any other half.
func (l Layout) Pattern(s string) (*Pattern, error) {
	p := &Pattern{}
	for _, one := range strings.Split(s, "|") {
		var out []masked
		for _, word := range strings.Fields(one) {
			if len(word)%2 != 0 {
				word += "."
			}
			from := len(out)
			for i, c := range word {
				if c != '.' && !IsDigit(c) {
					return nil, fmt.Errorf("%c is not a hex digit, nor a dot for any", c)
				}
				if i%2 == 0 {
					out = append(out, masked{})
				}
				m := &out[len(out)-1]
				m.val, m.mask = m.val<<4, m.mask<<4
				if c != '.' {
					m.val |= value(byte(c))
					m.mask |= 15
				}
			}
			if l.Little {
				slices.Reverse(out[from:])
			}
		}
		if len(out) > 0 {
			p.any = append(p.any, out)
		}
	}
	return p, nil
}

func matches(data []byte, p []masked) bool {
	for i, m := range p {
		if data[i]&m.mask != m.val {
			return false
		}
	}
	return true
}

// Next returns the first match that begins at an offset or after it, as from where to
// before where it is, or nil.
func (p *Pattern) Next(data []byte, from int) []int {
	var best []int
	for _, one := range p.any {
		end := len(data)
		if best != nil {
			end = min(end, best[0]+len(one)-1) // later ones are of no use
		}
		if at := first(data[:end], one, from); at < end {
			best = []int{at, at + len(one)}
		}
	}
	return best
}

// first returns where the first match of one alternative from an offset on begins, or the end of
// the data.
func first(data []byte, one []masked, from int) int {
	known := slices.IndexFunc(one, func(m masked) bool { return m.mask == 255 })
	for at := from; at+len(one) <= len(data); at++ {
		if known >= 0 {
			i := bytes.IndexByte(data[at+known:], one[known].val)
			if i < 0 || at+i+len(one) > len(data) {
				break
			}
			at += i
		}
		if matches(data[at:], one) {
			return at
		}
	}
	return len(data)
}

// Last returns the last match that ends at an offset or before it, or nil.
func (p *Pattern) Last(data []byte, before int) []int {
	var best []int
	for _, one := range p.any {
		for at := before - len(one); at >= 0 && (best == nil || at > best[0]); at-- {
			if matches(data[at:], one) {
				best = []int{at, at + len(one)}
				break
			}
		}
	}
	return best
}

// All returns every match, those that overlap one before left out.
func (p *Pattern) All(data []byte) (out [][]int) {
	// Where each alternative is next, as one that is rare is not to be looked for in all of the rest
	// after each match of another.
	next := make([]int, len(p.any))
	for i := range next {
		next[i] = -1
	}
	for at := 0; ; {
		best := len(data)
		to := best
		for i, one := range p.any {
			if next[i] < at {
				next[i] = first(data, one, at)
			}
			if next[i] < best {
				best, to = next[i], next[i]+len(one)
			}
		}
		if best == len(data) {
			return out
		}
		out, at = append(out, []int{best, to}), to
	}
}

// Package snippet reads snippets: text with places in it to fill in, as language
// servers and the snippet files of VS Code have them.
package snippet

import (
	"cmp"
	"slices"
	"strings"
)

// Snippet is a text and the places in it.
type Snippet struct {
	Text string
	// Stops are the places in the order to go to them. The last is where to end
	// up, and there always is one.
	Stops []Stop
}

// Stop is a place to fill in. It can be in several parts of the text, which are
// to have the same in them.
type Stop struct {
	Number int
	Parts  []Part // in the order of the text
}

// Part is a part of the text from one offset to another. Those that begin at the
// same offset are told apart by Order, which is that of the text. Last is the order of the last
// one that is in it, or its own: one at its end can also be behind it.
type Part struct{ From, To, Order, Last int }

// node is a piece of a snippet: text, or a stop or variable with what is in it.
type node struct {
	text     string
	stop     int // or -1
	variable string
	inner    []node
	has      bool // whether inner was given, even if it is empty
}

// Parse reads a snippet. Variables are asked of lookup, which says whether there
// is such a one. What is not right is text, as servers get that wrong at times.
func Parse(s string, lookup func(name string) (string, bool)) Snippet {
	p := parser{s: s, bad: map[int]bool{}}
	nodes := p.nodes("")
	defaults := map[int][]node{}
	collect(nodes, defaults)
	b := builder{lookup: lookup, defaults: defaults, stops: map[int]*Stop{}}
	b.build(nodes, 0)
	out := Snippet{Text: b.text.String()}
	if b.stops[0] == nil {
		end := len(out.Text)
		b.stops[0] = &Stop{Parts: []Part{{end, end, b.order, b.order}}}
	}
	for _, s := range b.stops {
		out.Stops = append(out.Stops, *s)
	}
	slices.SortFunc(out.Stops, func(a, b Stop) int {
		if a.Number == 0 || b.Number == 0 {
			return cmp.Compare(b.Number, a.Number) // it is the last
		}
		return cmp.Compare(a.Number, b.Number)
	})
	return out
}

// collect finds what is in each stop. It is only given in one of its parts.
func collect(nodes []node, to map[int][]node) {
	for _, n := range nodes {
		if _, ok := to[n.stop]; n.stop >= 0 && n.has && !ok {
			to[n.stop] = n.inner
		}
		collect(n.inner, to)
	}
}

type builder struct {
	text     strings.Builder
	lookup   func(string) (string, bool)
	defaults map[int][]node
	stops    map[int]*Stop
	order    int
	// open are the stops being built, as one that is in itself has no end.
	open []int
}

// maxText is more than anyone puts in a snippet. Stops in stops can multiply.
const (
	maxText  = 1 << 20
	maxParts = 10_000 // which can all be empty
)

func (b *builder) build(nodes []node, depth int) {
	for _, n := range nodes {
		if b.text.Len() > maxText || b.order > maxParts || depth > 50 {
			return
		}
		switch {
		case n.variable != "":
			v, ok := b.lookup(n.variable)
			switch {
			case ok && v != "":
				b.text.WriteString(v)
			case n.has:
				b.build(n.inner, depth+1)
			case !ok:
				b.text.WriteString(n.variable) // better than nothing
			}
		case n.stop >= 0:
			if slices.Contains(b.open, n.stop) {
				continue
			}
			inner := n.inner
			if !n.has {
				inner = b.defaults[n.stop]
			}
			s := b.stops[n.stop]
			if s == nil {
				s = &Stop{Number: n.stop}
				b.stops[n.stop] = s
			}
			i := len(s.Parts)
			s.Parts = append(s.Parts, Part{From: b.text.Len(), Order: b.order})
			b.order++
			b.open = append(b.open, n.stop)
			b.build(inner, depth+1)
			b.open = b.open[:len(b.open)-1]
			s.Parts[i].To, s.Parts[i].Last = b.text.Len(), b.order-1
		default:
			b.text.WriteString(n.text)
		}
	}
}

type parser struct {
	s     string
	at    int
	depth int
	// bad are the offsets of each $ that begins nothing, as its brace is never closed. All that
	// comes after one is read again as text, which would take twice as long for each in another.
	bad map[int]bool
}

// nodes reads up to one of the characters in end, or all of it.
func (p *parser) nodes(end string) []node {
	var out []node
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			out = append(out, node{text: text.String(), stop: -1})
			text.Reset()
		}
	}
	for p.at < len(p.s) {
		c := p.s[p.at]
		if strings.IndexByte(end, c) >= 0 {
			break
		}
		switch {
		case c == '\\' && p.at+1 < len(p.s) && strings.IndexByte(`$}\`, p.s[p.at+1]) >= 0:
			text.WriteByte(p.s[p.at+1])
			p.at += 2
			continue
		case c == '$':
			from := p.at
			if !p.bad[from] {
				if n, ok := p.special(); ok {
					flush()
					out = append(out, n)
					continue
				}
				p.bad[from] = p.at >= len(p.s)
			}
			p.at = from
		}
		text.WriteByte(c)
		p.at++
	}
	flush()
	return out
}

// special reads a stop or a variable. If there is none p.at is anywhere.
func (p *parser) special() (node, bool) {
	p.at++ // the $
	braces := p.take('{')
	n := node{stop: -1}
	if num := p.while(isDigit); num != "" {
		if len(num) > 6 {
			return n, false
		}
		n.stop = 0
		for _, c := range num {
			n.stop = n.stop*10 + int(c-'0')
		}
	} else if p.at < len(p.s) && !isDigit(p.s[p.at]) {
		n.variable = p.while(func(c byte) bool {
			return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || isDigit(c)
		})
	}
	if n.stop < 0 && n.variable == "" {
		return n, false
	}
	if !braces || p.take('}') {
		return n, true
	}
	switch {
	case p.take(':'):
		if p.depth >= 50 {
			return n, false
		}
		p.depth++
		n.inner, n.has = p.nodes("}"), true
		p.depth--
	case n.stop >= 0 && p.take('|'):
		// Of choices it is the first, which can be typed over.
		n.inner, n.has = []node{{text: p.choice(), stop: -1}}, true
	case p.take('/'):
		// What is to be made of it with a regex is left out.
		for p.at < len(p.s) && p.s[p.at] != '}' {
			if p.s[p.at] == '\\' || strings.HasPrefix(p.s[p.at:], "${") {
				p.at += 2
				if p.s[p.at-2] == '$' {
					p.while(func(c byte) bool { return c != '}' })
					p.at++
				}
				continue
			}
			p.at++
		}
	}
	return n, p.take('}')
}

func (p *parser) choice() string {
	var first strings.Builder
	done := false
	for p.at < len(p.s) {
		c := p.s[p.at]
		p.at++
		switch {
		case c == '\\' && p.at < len(p.s):
			c = p.s[p.at]
			p.at++
		case c == ',':
			done = true
		case c == '|':
			return first.String()
		}
		if !done {
			first.WriteByte(c)
		}
	}
	return first.String()
}

func (p *parser) take(c byte) bool {
	if p.at < len(p.s) && p.s[p.at] == c {
		p.at++
		return true
	}
	return false
}

func (p *parser) while(ok func(byte) bool) string {
	from := p.at
	for p.at < len(p.s) && ok(p.s[p.at]) {
		p.at++
	}
	return p.s[min(from, len(p.s)):min(p.at, len(p.s))]
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

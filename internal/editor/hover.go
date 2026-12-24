package editor

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode"

	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// Hover is a box with what a server says about what is at the cursor. The next
// key closes it, unless that is one to scroll it.
type Hover struct {
	blocks []block
	lines  []HoverLine // as they fit in a width
	width  int

	X, Y, W, H int // with its border
	top        int
	// Fixed is set for one that no key scrolls.
	Fixed bool
}

// HoverLine is a line of it: code, or else some text, or a line across.
type HoverLine struct {
	Code     *Document // or nil
	From, To int       // in the code
	Spans    []HoverSpan
	Rule     bool
}

// HoverSpan is text in one style.
type HoverSpan struct{ Text, Scope string }

// block is a paragraph, or something else that begins on a line of its own.
type block struct {
	code  *Document
	spans []HoverSpan
	// indent is how far the lines after the first are moved in, for a list.
	indent int
	rule   bool
	close  bool // whether it is right below the one before
}

const maxHoverWidth = 90

// Hover returns what is shown about the cursor, or nil.
func (e *Editor) Hover() *Hover { return e.hover }

// Lines returns the lines in sight.
func (h *Hover) Lines() []HoverLine {
	return h.lines[h.top:min(h.top+h.rows(), len(h.lines))]
}

// Place returns which lines are in sight, counting from 1, and how many there
// are.
func (h *Hover) Place() (from, to, all int) {
	return h.top + 1, min(h.top+h.rows(), len(h.lines)), len(h.lines)
}

func (h *Hover) rows() int { return max(h.H-2, 0) }

func (h *Hover) scroll(by int) {
	h.top = max(min(h.top+by, len(h.lines)-h.rows()), 0)
}

// showHover asks what there is to say about what is at the cursor.
func (e *Editor) showHover() {
	e.ask(question{method: "hover", what: "documentation", read: func(_ *server, answer json.RawMessage) (func(*Editor), error) {
		said, err := lsp.ParseHover(answer)
		if err != nil {
			return nil, err
		}
		blocks := hoverBlocks(said)
		return func(e *Editor) {
			if hints := e.hintBlocks(); len(hints) > 0 {
				if len(blocks) > 0 {
					blocks = append(blocks, block{rule: true})
				}
				blocks = append(blocks, hints...)
			}
			found := e.diagnosticsAt()
			for i := len(found) - 1; i >= 0; i-- {
				if len(blocks) > 0 {
					blocks = append([]block{{rule: true}}, blocks...)
				}
				blocks = append([]block{foundBlock(e.view.doc, found[i])}, blocks...)
			}
			if len(blocks) == 0 {
				e.say("there is nothing to say about this")
				return
			}
			e.hover = &Hover{blocks: blocks}
		}, nil
	}})
}

// foundBlock returns all of a message, which the last line of the screen can have
// no room for.
func foundBlock(doc *Document, d Diagnostic) block {
	b := block{spans: []HoverSpan{{d.Severity.String(), d.Severity.String()}, {": " + strings.ReplaceAll(d.Message, "\t", "    "), ""}}}
	if d.Code != "" {
		b.spans = append(b.spans, HoverSpan{" [" + d.Code + "]", "comment"})
	}
	if d.Link != "" {
		b.spans = append(b.spans, HoverSpan{"\n" + d.Link, "comment"})
	}
	for i, r := range d.Related {
		line := r.Range.Start.Line
		if at := d.places[i].Anchor; at >= 0 {
			line = doc.text.Line(at) // it has moved with the text
		}
		b.spans = append(b.spans, HoverSpan{fmt.Sprintf("\n%s:%d: ", (&Document{path: r.Path}).Name(), line+1), "comment"}, HoverSpan{strings.ReplaceAll(r.Message, "\t", "    "), ""})
	}
	return b
}

// placeHover gives the box its place: below the cursor, or above if there is
// more room.
func (e *Editor) placeHover() {
	h, v := e.hover, e.view
	if h == nil || e.w == 0 {
		return
	}
	h.lay(max(min(maxHoverWidth, e.w-4), 1))
	at := e.cursor(v)
	row, x := v.at(at)
	row += v.Y
	above, below := row, e.h-row-1
	h.W, h.H = min(h.widest()+4, e.w), min(len(h.lines)+2, max(e.h/2, 5))
	if h.H <= below || below >= above {
		h.H = min(h.H, below)
		h.Y = row + 1
	} else {
		h.H = min(h.H, above)
		h.Y = row - h.H
	}
	h.X = max(min(v.X+v.Gutter+x, e.w-h.W), 0)
	h.scroll(0)
}

// lay finds the lines that there are in a width.
func (h *Hover) lay(width int) {
	if h.width == width {
		return
	}
	h.width, h.lines = width, nil
	for i, b := range h.blocks {
		if i > 0 && !b.close && !b.rule && !h.blocks[i-1].rule {
			h.lines = append(h.lines, HoverLine{})
		}
		h.lines = append(h.lines, b.layout(width)...)
	}
}

func (h *Hover) widest() int {
	widest := 1
	for _, l := range h.lines {
		widest = max(widest, l.width())
	}
	return widest
}

func (l HoverLine) width() (n int) {
	if l.Code != nil {
		return text.Width(l.Code.text.Text(l.From, l.To))
	}
	for _, s := range l.Spans {
		n += text.Width(s.Text)
	}
	return n
}

// layout returns the lines of a block that has a width.
func (b block) layout(width int) []HoverLine {
	if b.rule {
		return []HoverLine{{Rule: true}}
	}
	var out []HoverLine
	if b.code != nil {
		t := b.code.text
		for line := range t.Lines() {
			from, end := t.LineStart(line), t.LineEnd(line)
			at, used := from, 0
			for at < end {
				next := t.NextGrapheme(at)
				w := term.Width(t.Text(at, next))
				if used+w > width && at > from {
					out = append(out, HoverLine{Code: b.code, From: from, To: at})
					from, used = at, 0
				}
				at, used = next, used+w
			}
			out = append(out, HoverLine{Code: b.code, From: from, To: end})
		}
		return out
	}

	// Lines end at spaces, which can be in the middle of a span.
	type cell struct {
		text, scope string
		width       int
	}
	var line []cell
	used, space, start := 0, -1, 0 // space is the last one in the line
	emit := func(cells []cell) {
		var l HoverLine
		for _, c := range cells {
			if n := len(l.Spans); n > 0 && l.Spans[n-1].Scope == c.scope {
				l.Spans[n-1].Text += c.text
			} else {
				l.Spans = append(l.Spans, HoverSpan{c.text, c.scope})
			}
		}
		out = append(out, l)
	}
	begin := func(rest []cell) {
		line, used, space, start = nil, 0, -1, 0
		if b.indent > 0 && b.indent < width/2 {
			line, used, start = []cell{{strings.Repeat(" ", b.indent), "", b.indent}}, b.indent, 1
		}
		for _, c := range rest {
			line, used = append(line, c), used+c.width
		}
	}
	for _, s := range b.spans {
		t := text.New(s.Text)
		for at := 0; at < t.Len(); {
			next := t.NextGrapheme(at)
			c := cell{t.Text(at, next), s.Scope, term.Width(t.Text(at, next))}
			at = next
			if c.text == "\n" {
				emit(line)
				begin(nil)
				continue
			}
			if used+c.width > width && len(line) > start {
				switch {
				case c.text == " ":
					emit(line)
					begin(nil)
					continue
				case space > start:
					rest := line[space+1:]
					emit(line[:space])
					begin(append([]cell(nil), rest...))
				default:
					emit(line) // a word that is too long
					begin(nil)
				}
			}
			if c.text == " " {
				space = len(line)
			}
			line, used = append(line, c), used+c.width
		}
	}
	emit(line)
	return out
}

var (
	heading  = regexp.MustCompile(`^ {0,3}#{1,6} +(.*?)[ #]*$`)
	listItem = regexp.MustCompile(`^( *)([-*+]|[0-9]{1,3}[.)]) +(.*)$`)
	rule     = regexp.MustCompile(`^ {0,3}(-[ -]*-[ -]*-|\*[ *]*\*[ *]*\*|_[ _]*_[ _]*_)[ ]*$`)
)

// hoverBlocks reads Markdown, as much of it as servers use. What it does not
// know stays as it is written, which can be read too.
func hoverBlocks(said lsp.Hover) []block {
	var out []block
	if strings.TrimSpace(said.Text) == "" {
		return nil
	}
	if said.Plain {
		return []block{{spans: []HoverSpan{{strings.ReplaceAll(strings.TrimSpace(said.Text), "\t", "    "), ""}}}}
	}
	var para []string // the paragraph so far
	var item block    // what it is part of
	end := func() {
		if len(para) > 0 {
			item.spans = append(item.spans, inline(strings.TrimRight(strings.Join(para, ""), " \n"), "", 0)...)
			out = append(out, item)
		}
		para, item = nil, block{}
	}
	lines := strings.Split(strings.ReplaceAll(said.Text, "\t", "    "), "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			end()
			fence, from := trimmed[:3], i+1
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence); i++ {
			}
			lang, _, _ := strings.Cut(strings.TrimSpace(strings.TrimLeft(trimmed, fence[:1])), " ")
			out = append(out, codeBlock(lines[from:min(i, len(lines))], lang))
		case trimmed == "":
			end()
		case len(para) == 0 && strings.HasPrefix(line, "    ") && !listItem.MatchString(line):
			from := i
			for i+1 < len(lines) && (strings.HasPrefix(lines[i+1], "    ") || strings.TrimSpace(lines[i+1]) == "") {
				i++
			}
			var code []string
			for _, l := range lines[from : i+1] {
				code = append(code, strings.TrimPrefix(l, "    "))
			}
			out = append(out, codeBlock(code, ""))
		case rule.MatchString(line):
			end()
			if n := len(out); n > 0 && !out[n-1].rule {
				out = append(out, block{rule: true})
			}
		case heading.MatchString(line):
			end()
			out = append(out, block{spans: inline(heading.FindStringSubmatch(line)[1], "markup.heading", 0)})
		case listItem.MatchString(line):
			m := listItem.FindStringSubmatch(line)
			inList := item.indent > 0 && len(para) > 0
			end()
			mark := m[2]
			if len(mark) == 1 {
				mark = "•"
			}
			lead := m[1] + mark + " "
			item = block{spans: []HoverSpan{{lead, ""}}, indent: text.Width(lead), close: inList}
			para = []string{m[3] + " "}
		default:
			// Two spaces or a backslash at the end of a line break it there.
			br := " "
			if strings.HasSuffix(line, "  ") || strings.HasSuffix(line, `\`) {
				trimmed, br = strings.TrimSuffix(trimmed, `\`), "\n"
			}
			para = append(para, trimmed+br)
		}
	}
	end()
	for len(out) > 0 && out[len(out)-1].rule {
		out = out[:len(out)-1]
	}
	return out
}

func codeBlock(lines []string, lang string) block {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	d := &Document{text: text.New(strings.Join(lines, "\n")), eol: "\n", indent: defaultIndent}
	if l := syntax.Lookup(lang); l != nil {
		none := unchanged(d.text.Len())
		d.syntax = structure{lang: l, tree: l.Parse(d.text, nil, none), since: none}
	}
	return block{code: d}
}

// inline reads what can be in a paragraph. All of it has a scope already, and is in some links.
//
// A text can have any number of what begins something and nothing that ends it. That is not looked
// for each time, as it would take minutes for one of nothing but brackets.
func inline(s, scope string, links int) []HoverSpan {
	const maxLinks = 3   // in each other, such as an image in a link
	var ends map[int]int // where each bracket is closed, once there is one
	lastParen := -1      // the last ) then
	var out []HoverSpan
	var plain strings.Builder
	flush := func() {
		if plain.Len() > 0 {
			out = append(out, HoverSpan{html.UnescapeString(plain.String()), scope})
			plain.Reset()
		}
	}
	for i := 0; i < len(s); {
		rest := s[i:]
		switch c := s[i]; {
		case c == '\\' && len(rest) > 1 && rest[1] < unicode.MaxASCII && (unicode.IsPunct(rune(rest[1])) || unicode.IsSymbol(rune(rest[1]))):
			flush()
			out = append(out, HoverSpan{rest[1:2], scope}) // not to be taken for more
			i += 2
			continue
		case c == '`':
			ticks := len(rest) - len(strings.TrimLeft(rest, "`"))
			n := strings.Index(rest[ticks:], rest[:ticks])
			if n < 0 { // nor does a part of them begin anything
				plain.WriteString(rest[:ticks])
				i += ticks
				continue
			}
			if n > 0 {
				flush()
				code := rest[ticks : ticks+n]
				if len(code) > 2 && code[0] == ' ' && code[len(code)-1] == ' ' {
					code = code[1 : len(code)-1]
				}
				out = append(out, HoverSpan{code, "markup.raw.inline"})
				i += 2*ticks + n
				continue
			}
		case c == '[' && links < maxLinks:
			if ends == nil {
				ends, lastParen = closedAt(s), strings.LastIndexByte(s, ')')
			}
			// Where a link goes to is of no use here.
			if end := ends[i]; end > 0 && end < lastParen && s[end+1] == '(' {
				flush()
				out = append(out, inline(s[i+1:end], "markup.link.text", links+1)...)
				i = end + strings.IndexByte(s[end:], ')') + 1
				continue
			}
		case (c == '*' || c == '_') && !(i > 0 && isWordByte(s[i-1])):
			mark, to := rest[:1], "markup.italic"
			if strings.HasPrefix(rest, mark+mark) {
				mark, to = rest[:2], "markup.bold"
			}
			inner := rest[len(mark):]
			n := strings.Index(inner, mark)
			after := len(mark) + n + len(mark)
			if n > 0 && inner[0] != ' ' && inner[n-1] != ' ' && !(after < len(rest) && isWordByte(rest[after])) {
				flush()
				out = append(out, inline(inner[:n], to, links)...)
				i += after
				continue
			}
		}
		plain.WriteByte(s[i])
		i++
	}
	flush()
	return out
}

func isWordByte(c byte) bool {
	return c == '_' || c >= 0x80 || unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c))
}

// closedAt returns where the ] is that goes with each [ in a text.
func closedAt(s string) map[int]int {
	out := map[int]int{}
	var open []int
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			open = append(open, i)
		case ']':
			if n := len(open); n > 0 {
				out[open[n-1]] = i
				open = open[:n-1]
			}
		}
	}
	return out
}

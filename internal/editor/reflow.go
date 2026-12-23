package editor

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// Only the space between words changes, and only where it has to. So cursors and marks stay at the
// words that they are at, whatever moves to another line.

const (
	defaultTextWidth = 80
	minTextWidth     = 10
)

// prose has the languages that are mostly text, with how many spaces more than what is around it
// make a line code. In a text of no known language nothing does.
var prose = map[string]int{"markdown": 4, "djot": 4, "git-commit": 4, "rst": 1, "org": 1, "typst": 1, "latex": math.MaxInt, "mail": math.MaxInt}

var (
	quoteSign  = regexp.MustCompile(`^(> ?)+`)
	listMarker = regexp.MustCompile(`^([-*+•]|\d{1,9}[.)])[ \t]+`)
	fenceSign  = regexp.MustCompile("^(```+|~~~+)")
	// apart are lines that are something of their own: headings, tables, tags and names of links.
	apart = regexp.MustCompile(`^(#+ |\||<|\[[^\]]+\]:)`)
	// tagged is a line that starts with what a documentation tool looks for, as in @param, or with
	// a word such as TODO: or NOTE(me).
	tagged = regexp.MustCompile(`^([@\\][a-zA-Z]|[A-Z]{3,}[:(])`)
)

// reflow fits text to a width in columns, or with 0 to the one from the settings.
func (e *Editor) reflow(width int) error {
	v, d := e.view, e.view.doc
	if d.hex != nil {
		return errNotInHex
	}
	if width == 0 {
		width = e.textWidth(d)
	}
	if width < minTextWidth {
		return fmt.Errorf("a width of %d is too small: %d is the least", width, minTextWidth)
	}
	t := d.text
	f := &reflower{e: e, d: d, t: t, width: width, tab: d.TabWidth(), deep: math.MaxInt}
	f.runs = &lineRuns{end: t.Lines(), alike: func(a, b int) bool {
		sign, ok := f.filled(a)
		other, ok2 := f.filled(b)
		return ok && ok2 && sign == other
	}}
	f.prose = d.syntax.lang == nil
	if !f.prose {
		f.deep, f.prose = prose[d.syntax.lang.Name]
		if !f.prose {
			f.deep = 1
		}
	}

	next := 0 // the first line that is not done yet
	for _, r := range v.sel.Ranges() {
		first, last := lines(t, r)
		if r.Empty() || t.NextGrapheme(r.From()) >= r.To() {
			first, last = f.around(first)
		}
		if first = max(first, next); first <= last {
			f.lines(first, last)
			next = last + 1
		}
	}
	if !f.found {
		if !f.prose {
			return errors.New("there is no comment here to reflow, and code stays as it is")
		}
		return errors.New("there is no text here to reflow")
	}
	added := 0
	for _, c := range f.changes {
		added += len(c.Text)
	}
	switch {
	case added > maxAdded:
		return errTooMuch // there is a very long indentation in front of many words
	case len(f.changes) == 0:
		e.say("it is as wide as %d columns allow already", width)
		return nil
	}
	e.changeLines(f.changes)
	e.mode = Normal
	return nil
}

// textWidth returns how wide text is to be in a document.
func (e *Editor) textWidth(d *Document) int {
	switch {
	case d.conf.MaxLine >= minTextWidth:
		return d.conf.MaxLine
	case e.options.TextWidth > 0:
		return e.options.TextWidth
	}
	return defaultTextWidth
}

// reflowTyped is :reflow.
func (e *Editor) reflowTyped(arg string, _ bool) error {
	if arg == "" {
		return e.reflow(0)
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n < 1 {
		return fmt.Errorf("%q is not a number of columns", arg)
	}
	return e.reflow(n)
}

type reflower struct {
	e          *Editor
	d          *Document
	t          text.Rope
	width, tab int
	prose      bool
	deep       int
	runs       *lineRuns // of lines that belong with each other

	found   bool // whether there was any text
	changes []edit.Change
	para    paragraph
}

// paragraph is text that is filled as one.
type paragraph struct {
	words []edit.Range
	first string // what is before the first word on its line
	hang  string // what the lines after it start with
	// indent is where a line has to start to be a part of it.
	indent int
}

// sign returns what a line has before its text that all lines of the text have, which is empty in
// plain text. ok is false if the line is not text.
func (f *reflower) sign(line int) (sign string, ok bool) {
	start, end := f.t.LineStart(line), f.t.LineEnd(line)
	if f.prose {
		return quoteSign.FindString(f.t.Text(start, end)), true
	}
	c, ok := f.d.commentOn(line, end)
	return c.sign, ok && c.sign != ""
}

// around returns the lines that belong with one that only has a cursor: the paragraph, or the
// whole comment.
func (f *reflower) around(line int) (first, last int) {
	first, last = f.runs.around(line)
	if sign, ok := f.sign(line); ok && f.prose && !blank(f.t, line) && f.body(line, sign) == "" {
		// The empty line of a quote is a part of both paragraphs beside it.
		sign = strings.TrimRight(sign, " ")
		if s, ok := f.filled(line - 1); ok && s == sign {
			first, _ = f.runs.around(line - 1)
		}
		if s, ok := f.filled(line + 1); ok && s == sign {
			_, last = f.runs.around(line + 1)
		}
	}
	return first, last
}

// filled returns the sign of a line without the space after it. ok is false if there is no such
// line, or no text on it.
func (f *reflower) filled(line int) (sign string, ok bool) {
	if line < 0 || line >= f.t.Lines() {
		return "", false
	}
	if sign, ok = f.sign(line); !ok || f.prose && f.body(line, sign) == "" {
		return "", false
	}
	return strings.TrimRight(sign, " "), true
}

// body returns the text of a line after its sign.
func (f *reflower) body(line int, sign string) string {
	return strings.TrimRight(f.t.Text(f.t.LineStart(line)+len(sign), f.t.LineEnd(line)), " \t")
}

// lines fits some lines.
func (f *reflower) lines(first, last int) {
	for first <= last {
		sign, ok := f.sign(first)
		if !ok {
			first++
			continue
		}
		end := first
		for end < last {
			s, ok := f.sign(end + 1)
			if !ok || strings.TrimRight(s, " ") != strings.TrimRight(sign, " ") {
				break
			}
			end++
		}
		f.region(first, end)
		first = end + 1
	}
}

// region fits lines that have the same sign.
func (f *reflower) region(first, last int) {
	base := math.MaxInt // the least that a line is indented by
	spaced := false     // whether a comment has a space after its sign anywhere
	for i := first; i <= last; i++ {
		sign, _ := f.sign(i)
		if body := f.body(i, sign); strings.ContainsFunc(body, isAlnum) {
			indent := f.columns(spaceOf(body), 0)
			if f.prose || indent > 0 == spaced {
				base = min(base, indent)
			} else if indent > 0 {
				base, spaced = indent, true
			}
		}
	}
	fence, list := f.fenceBefore(first), -1 // list is where the text of the last item starts
	for i := first; i <= last; i++ {
		sign, _ := f.sign(i)
		body := f.body(i, sign)
		ws := spaceOf(body)
		s, indent := body[len(ws):], f.columns(ws, 0)
		mark := fenceSign.FindString(s)
		switch {
		case fence != "":
			if strings.HasPrefix(mark, fence) || i > 0 && s == fence {
				fence = ""
			}
			continue
		case mark != "":
			f.flush()
			fence = mark
			continue
		case s == "":
			f.flush()
			continue
		case spaced && indent == 0, // most likely code that is not to run
			!strings.ContainsFunc(s, isAlnum) || apart.MatchString(s) || f.isNote(s):
			f.flush()
			continue
		}
		at := f.t.LineStart(i) + len(sign) + len(ws)
		if indent < list {
			list = -1
		}
		marker := listMarker.FindString(s)
		open := len(f.para.words) > 0
		switch {
		case marker != "" && (indent-base < f.deep || list >= 0 || open || !f.markdown()):
			f.flush()
			list = f.columns(ws+marker, 0)
			f.para = paragraph{first: sign + ws + marker, hang: sign + ws + strings.Repeat(" ", list-indent), indent: list}
			at, s = at+len(marker), s[len(marker):]
		case open && !tagged.MatchString(s) && (indent == f.para.indent || f.markdown() || list >= 0 && f.para.indent == list && indent > f.columns(f.para.outer(sign), 0)):
			// It goes on with the text before it.
		case indent-base >= f.deep && (list < 0 || indent-list >= f.deep):
			f.flush() // code
			continue
		default:
			f.flush()
			f.para = paragraph{first: sign + ws, hang: sign + ws, indent: indent}
		}
		f.words(s, at)
		if raw := f.t.Text(f.t.LineStart(i), f.t.LineEnd(i)); f.markdown() && (strings.HasSuffix(raw, "  ") || strings.HasSuffix(raw, `\`)) {
			f.flush() // a line break that is meant
		}
	}
	f.flush()
}

// outer returns the indentation of the marker of a list item.
func (p *paragraph) outer(sign string) string { return spaceOf(p.first[len(sign):]) }

func (f *reflower) markdown() bool { return f.prose && f.deep == 4 }

// isNote reports whether a line of a text is a comment for who writes it.
func (f *reflower) isNote(s string) bool {
	if !f.prose || f.d.syntax.lang == nil {
		return false
	}
	before, _ := f.d.syntax.lang.Comment()
	return before != "" && strings.HasPrefix(s, before) || f.d.syntax.lang.Name == "latex" && strings.HasPrefix(s, `\`)
}

// fenceBefore returns what the code that a line of Markdown is in started with, or nothing.
func (f *reflower) fenceBefore(line int) (fence string) {
	if !f.markdown() {
		return ""
	}
	for i := range line + 1 {
		s := strings.TrimSpace(f.t.Text(f.t.LineStart(i), f.t.LineEnd(i)))
		if i == 0 && s == "---" {
			fence = "---" // settings at the start of the file
			if line == 0 {
				return fence
			}
			continue
		}
		if i == line {
			break
		}
		mark := fenceSign.FindString(s)
		switch {
		case fence == "---":
			if s == fence {
				fence = ""
			}
		case fence == "":
			fence = mark
		case strings.HasPrefix(mark, fence):
			fence = ""
		}
	}
	return fence
}

func isAlnum(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }

// words adds the words of a line, which starts at an offset. A space that is not to be broken is
// a part of a word.
func (f *reflower) words(s string, at int) {
	f.found = true
	for i := 0; i < len(s); {
		if s[i] == ' ' || s[i] == '\t' {
			i++
			continue
		}
		n := strings.IndexAny(s[i:], " \t")
		if n < 0 {
			n = len(s) - i
		}
		f.para.words = append(f.para.words, edit.Range{Anchor: at + i, Head: at + i + n})
		i += n
	}
}

// startsNew reports whether a line that starts with a word would no longer be a part of the text
// before it.
func startsNew(word string) bool {
	return !strings.ContainsFunc(word, isAlnum) || listMarker.MatchString(word+" ") || fenceSign.MatchString(word) ||
		apart.MatchString(word+" ") || tagged.MatchString(word) || word[0] == '>'
}

// flush breaks the paragraph into lines, and starts another.
func (f *reflower) flush() {
	p := f.para
	f.para = paragraph{}
	if len(p.words) == 0 {
		return
	}
	next, hang := f.d.eol+p.hang, f.columns(p.hang, 0)
	col := f.columns(p.first, 0)
	for i := 0; i < len(p.words); {
		// A word that cannot start a line goes with the one before it.
		n, width := i, 0
		for {
			w := p.words[n]
			width += f.columns(f.t.Text(w.From(), w.To()), 0)
			if n++; n == len(p.words) || !startsNew(f.t.Text(p.words[n].From(), p.words[n].To())) {
				break
			}
			width++
		}
		between := ""
		if i > 0 {
			between = " "
			if col++; col+width > f.width {
				between, col = next, hang
			}
			f.put(p.words[i-1].To(), p.words[i].From(), between)
		}
		for j := i + 1; j < n; j++ {
			f.put(p.words[j-1].To(), p.words[j].From(), " ")
		}
		col += width
		i = n
	}
}

// put has some text take the place of the space between two words, if it is not there already.
func (f *reflower) put(from, to int, s string) {
	if f.t.Text(from, to) != s {
		f.changes = append(f.changes, edit.Change{From: from, To: to, Text: s})
	}
}

// columns returns how wide a text is that starts at a column.
func (f *reflower) columns(s string, col int) int {
	from := col
	for {
		before, after, tab := strings.Cut(s, "\t")
		col += text.Width(before)
		if !tab {
			return col - from
		}
		col += f.tab - col%f.tab
		s = after
	}
}

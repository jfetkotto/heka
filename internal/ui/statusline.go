package ui

import (
	"fmt"
	"strings"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// statusColours are the styles of the sections in one mode.
type statusColours struct {
	outer  term.Style // a and z
	middle term.Style // b and y
	inner  term.Style // c and x
}

// components has what each component shows, which can be nothing.
var components = map[config.Component]func(*editor.Editor, *editor.View) string{
	"mode": func(ed *editor.Editor, v *editor.View) string { return modeOf(ed, v).String() },
	"file": func(_ *editor.Editor, v *editor.View) string {
		if v.Doc().Modified() {
			return v.Doc().Name() + " [+]"
		}
		return v.Doc().Name()
	},
	"keys": func(ed *editor.Editor, v *editor.View) string {
		if v != ed.View() {
			return ""
		}
		return ed.Pending()
	},
	"recording": func(ed *editor.Editor, v *editor.View) string {
		if ed.Recording() == 0 || v != ed.View() {
			return ""
		}
		return "[" + string(ed.Recording()) + "]"
	},
	"selections": func(_ *editor.Editor, v *editor.View) string {
		if v.Selection().Len() == 1 {
			return ""
		}
		return fmt.Sprintf("%d/%d sels", v.Selection().PrimaryIndex()+1, v.Selection().Len())
	},
	"diagnostics": func(*editor.Editor, *editor.View) string { return "" }, // it has several colours: see counts
	"progress": func(ed *editor.Editor, v *editor.View) string {
		if v != ed.View() {
			return ""
		}
		return fit(ed.Progress(), 40)
	},
	"branch": func(_ *editor.Editor, v *editor.View) string { return v.Doc().Branch() },
	"language": func(_ *editor.Editor, v *editor.View) string {
		if v.Doc().InHex() {
			return "xxd"
		}
		return v.Doc().Language()
	},
	"encoding": func(_ *editor.Editor, v *editor.View) string {
		if name := v.Doc().Encoding(); name != "utf-8" {
			return name
		}
		return ""
	},
	"line-ending": func(_ *editor.Editor, v *editor.View) string { return v.Doc().LineEnding() },
	"indent":      func(_ *editor.Editor, v *editor.View) string { return v.Doc().Indentation() },
	"position": func(ed *editor.Editor, v *editor.View) string {
		at := statusCursor(ed, v)
		return fmt.Sprintf("%d:%d", v.Doc().Text().Line(at)+1, editor.Column(v.Doc().Text(), at, v.Doc().TabWidth())+1)
	},
	"percent": func(ed *editor.Editor, v *editor.View) string {
		t := v.Doc().Text()
		return fmt.Sprintf("%d%%", 100*(t.Line(statusCursor(ed, v))+1)/t.Lines())
	},
	"lines": func(_ *editor.Editor, v *editor.View) string { return fmt.Sprintf("%d lines", v.Doc().Text().Lines()) },
}

func modeOf(ed *editor.Editor, v *editor.View) editor.Mode {
	if v == ed.View() {
		return ed.Mode()
	}
	return editor.Normal
}

func statusCursor(ed *editor.Editor, v *editor.View) int {
	return cursorOf(v.Doc().Text(), v.Selection().Primary(), modeOf(ed, v) == editor.Insert)
}

// piece is a part of the line that has one style.
type piece struct {
	text  string
	style term.Style
	// filled is set for a separator that leads from one colour to another.
	filled bool
	// thin is set for a separator within a section.
	thin bool
	// mode is set for what only the view in use shows.
	mode bool
}

// section is a list of components in one style.
type section struct {
	show  []config.Component
	style term.Style
}

// pieces returns what one side of the line has in it. inner is the style of
// what is between the two sides.
func (l *look) pieces(ed *editor.Editor, v *editor.View, sections []section, inner term.Style, right bool) []piece {
	filled, thin := l.statusline.SectionSeparators.Left, l.statusline.ComponentSeparators.Left
	if right {
		filled, thin = l.statusline.SectionSeparators.Right, l.statusline.ComponentSeparators.Right
	}
	var out []piece
	// between adds the separator between two sections. The shape is always
	// that of the one nearer to the end of the line. It would not show if both
	// have one background, and the thin one is for what is in one section.
	between := func(a, b term.Style) {
		if a.Bg == b.Bg {
			return
		}
		if right {
			a, b = b, a
		}
		out = append(out, piece{text: filled, style: leading(a, b), filled: true})
	}
	var last *term.Style
	for i := range sections {
		style, first := sections[i].style, true
		for _, c := range sections[i].show {
			s, counts := components[c](ed, v), []piece(nil)
			if c == "diagnostics" {
				counts = l.counts(v.Doc(), style)
			}
			if c == "branch" && s != "" {
				counts = l.branch(ed, v.Doc(), s, style)
			}
			if s == "" && counts == nil {
				continue
			}
			switch {
			case !first:
				out = append(out, piece{text: thin, style: l.separatorOn(style), thin: true})
			case last != nil:
				between(*last, style)
			case right:
				between(inner, style)
			}
			if counts != nil {
				out = append(out, counts...)
			} else {
				out = append(out, piece{text: " " + s + " ", style: style, mode: c == "mode"})
			}
			last, first = &style, false
		}
	}
	if last != nil && !right {
		between(*last, inner)
	}
	return out
}

// branch returns the branch with how its files differ from the last commit.
func (l *look) branch(ed *editor.Editor, d *editor.Document, name string, section term.Style) []piece {
	if l.git.BranchSymbol != "" {
		name = l.git.BranchSymbol + " " + name
	}
	state, known := ed.BranchState(d)
	coloured := func(kind editor.GitKind) term.Style {
		st := section
		st.Fg = l.changes[kind][0].Fg
		return st
	}
	style := section
	if known && l.git.BranchColours {
		if style = coloured(editor.GitAdded); state.Dirty {
			style = coloured(editor.GitDeleted)
		}
	}
	out := []piece{{text: " " + name, style: style}}
	if l.git.BranchChanges {
		if state.Added > 0 {
			out = append(out, piece{text: fmt.Sprintf(" +%d", state.Added), style: coloured(editor.GitAdded)})
		}
		if state.Removed > 0 {
			out = append(out, piece{text: fmt.Sprintf(" -%d", state.Removed), style: coloured(editor.GitDeleted)})
		}
	}
	return append(out, piece{text: " ", style: section})
}

// counts returns how many things of each severity were found, in their colours.
func (l *look) counts(d *editor.Document, section term.Style) []piece {
	var n [lsp.Hint + 1]int
	for _, f := range d.Diagnostics() {
		n[f.Severity]++
	}
	var out []piece
	for sev := lsp.Error; sev <= lsp.Hint; sev++ {
		if n[sev] == 0 {
			continue
		}
		style := section
		style.Fg = l.severities[sev].plain.Fg
		out = append(out, piece{text: " " + l.severities[sev].symbol, style: style}, piece{text: fmt.Sprintf(" %d", n[sev]), style: section})
	}
	if out != nil {
		out = append(out, piece{text: " ", style: section})
	}
	return out
}

// leading returns the style of a shape that leads from the background of a to
// that of b.
func leading(a, b term.Style) term.Style {
	if a.Bg == 0 {
		// The terminal's background cannot be asked for as a foreground.
		return term.Style{Fg: b.Bg, Attrs: term.Reverse}
	}
	return term.Style{Fg: a.Bg, Bg: b.Bg}
}

// separatorOn returns the style of a thin separator in a section.
func (l *look) separatorOn(section term.Style) term.Style {
	if section.Bg != l.status.Bg {
		return section // the style for separators is made for the line itself
	}
	return l.statusSeparator
}

func widthOf(pieces []piece) int {
	n := 0
	for _, p := range pieces {
		n += text.Width(p.text)
	}
	return n
}

func drawStatus(s *term.Screen, ed *editor.Editor, l *look, v *editor.View) {
	y, end := v.Y+v.H-1, v.X+v.W
	focused := v == ed.View()
	c := l.modes[modeOf(ed, v)]
	line := l.statusline
	a, b, cc := section{line.A, c.outer}, section{line.B, c.middle}, section{line.C, c.inner}
	xx, yy, z := section{line.X, c.inner}, section{line.Y, c.middle}, section{line.Z, c.outer}

	// What does not fit goes, the least important first.
	var left, right []piece
	for _, drop := range []*section{nil, &xx, &b, &yy, &z} {
		if drop != nil {
			drop.show = nil
		}
		left = l.pieces(ed, v, []section{a, b, cc}, c.inner, false)
		right = l.pieces(ed, v, []section{xx, yy, z}, c.inner, true)
		if widthOf(left)+widthOf(right) <= v.W {
			break
		}
	}

	fill := c.inner
	if !focused {
		// Everything stays where it is in the view in use, so that nothing
		// jumps when going from one to the other.
		fill = l.statusInactive
		for _, side := range [][]piece{left, right} {
			for i := range side {
				p := &side[i]
				afterMode := p.thin && i > 0 && side[i-1].mode
				if p.style = fill; p.mode || p.filled || afterMode {
					p.text = strings.Repeat(" ", text.Width(p.text))
				}
			}
		}
	}
	s.Fill(v.X, y, v.W, 1, fill)
	x := v.X
	for _, p := range left {
		x = s.Text(x, y, end, p.text, p.style)
	}
	x = end - widthOf(right)
	for _, p := range right {
		x = s.Text(x, y, end, p.text, p.style)
	}
}

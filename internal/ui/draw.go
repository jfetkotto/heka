package ui

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// look is how things look: the styles of a theme, and the cursor's shapes.
type look struct {
	searched term.Style // what matches a search
	theme    *config.Theme
	// scopes has the styles that were asked for so far, as finding one means
	// trying several names.
	scopes map[string]scopeStyle

	todo                      editor.TodoWords
	todoColours               map[string]string // the names of their colours
	rainbow                   []term.Style      // for brackets by their depth, or nil
	absolute                  bool              // line numbers do not count from the cursor
	text                      term.Style        // what all the others are drawn over
	number, currentNumber     term.Style
	selected, primarySelected term.Style
	cursor                    term.Style
	primaryCursor             term.Style
	ownCursor                 bool // whether the theme has a style for it
	status, statusInactive    term.Style
	separator                 term.Style
	lines                     config.LineSize // of the lines between views
	statusSeparator           term.Style
	statusline                config.Statusline
	bufferline                config.Bufferline
	tab, tabActive            term.Style
	tabFill, tabSeparator     term.Style
	tabs                      []tabSpan // where they were last drawn
	guides                    config.IndentGuides
	rulers                    config.Rulers
	tabSymbol                 string // or "" for none
	foldSymbol                string
	guide, ruler, whitespace  term.Color
	inlays                    [lsp.InlayParameter + 1]term.Style // by kind, over the text
	preview                   string                             // the symbol of a colour
	uses                      [2]term.Style                      // of the name at the cursor: where it is read, and where set
	found                     config.Diagnostics
	severities                [lsp.Hint + 1]severityStyle
	modes                     map[editor.Mode]statusColours
	message, err, prompt      term.Style
	menu, menuChosen          term.Style
	active                    term.Style // the parameter being typed
	border                    term.Style // of what opens over the text
	picked, match             term.Style // in a picker
	revealed                  term.Color // behind the line that a preview is to show
	mark                      term.Style // in the gutter
	added, removed            term.Style // in a difference
	git                       config.Git
	differs                   [editor.DiffNote + 1]differing
	conflicts                 [editor.ConflictTheirs + 1]differing
	filler                    term.Style
	changes                   [editor.GitDeleted + 1][2]term.Style // by kind, and whether it is staged
	label                     term.Style                           // of words to go to
	logos                     []logo                               // made when they are first shown
	shapes                    map[editor.Mode]term.CursorShape
}

// severityStyle is how something found by a server looks.
type severityStyle struct {
	symbol string
	plain  term.Style // of the symbol and the message
	under  term.Style // goes over the text
}

type scopeStyle struct {
	style term.Style
	ok    bool
}

func newLook(t *config.Theme, cfg config.Editor) *look {
	shape := cfg.CursorShape
	l := &look{theme: t, statusline: cfg.Statusline, bufferline: cfg.Bufferline, scopes: map[string]scopeStyle{}, shapes: map[editor.Mode]term.CursorShape{
		editor.Normal: term.CursorShape(shape.Normal),
		editor.Select: term.CursorShape(shape.Select),
		editor.Insert: term.CursorShape(shape.Insert),
	}}
	l.text = t.Style("ui.text").Over(t.Style("ui.background"))
	over := func(scope string) term.Style { return t.Style(scope).Over(l.text) }
	l.number, l.currentNumber = over("ui.linenr"), over("ui.linenr.selected")
	words, _ := cfg.Todo() // the config was checked when it was read
	l.todoColours = map[string]string{}
	for _, w := range words {
		l.todo = append(l.todo, w.Word)
		l.todoColours[w.Word] = w.Colour
	}
	if cfg.RainbowBrackets {
		l.rainbow = t.Rainbow()
	}
	l.absolute = cfg.LineNumbers == config.NumbersAbsolute
	l.guides, l.rulers = cfg.IndentGuides, cfg.Rulers
	if cfg.VisibleTabs.Show {
		l.tabSymbol = cfg.VisibleTabs.Symbol
	}
	l.foldSymbol = cfg.Folding.Symbol
	l.guide, l.ruler = l.virtual("ui.virtual.indent-guide"), l.virtual("ui.virtual.ruler")
	l.whitespace = l.virtual("ui.virtual.whitespace")
	for kind, scope := range []string{"ui.virtual.inlay-hint", "ui.virtual.inlay-hint.type", "ui.virtual.inlay-hint.parameter"} {
		st, _ := t.Find(scope)
		if st == t.Style("ui.virtual") {
			st, _ = t.Find("comment") // there is none for them
			st.Bg = 0
		}
		l.inlays[kind] = st.Over(l.text)
		if l.inlays[kind] == l.text {
			l.inlays[kind].Attrs |= term.Dim // it must not pass for text
		}
	}
	l.preview = cfg.ColourPreviews.Symbol
	l.uses = usesOf(t, l.text)
	l.found = cfg.Diagnostics
	for sev, symbol := range map[lsp.Severity]string{lsp.Error: l.found.Error, lsp.Warning: l.found.Warning, lsp.Info: l.found.Info, lsp.Hint: l.found.Hint} {
		st := severityStyle{symbol: symbol}
		if s, ok := t.Find("diagnostic." + sev.String()); ok {
			st.under = s
		}
		plain, _ := t.Find(sev.String())
		if plain.Fg == 0 {
			plain.Fg = st.under.UnderlineColor // some themes have only this
		}
		if plain.Fg == 0 {
			plain.Fg = term.Palette(map[lsp.Severity]uint8{lsp.Error: 1, lsp.Warning: 3, lsp.Info: 4, lsp.Hint: 6}[sev])
		}
		st.plain = plain.Over(l.text)
		if st.under == (term.Style{}) {
			st.under = term.Style{Underline: term.CurlUnderline, UnderlineColor: plain.Fg}
		}
		l.severities[sev] = st
	}
	// These go over the text, whatever its style.
	l.selected, l.primarySelected = t.Style("ui.selection"), t.Style("ui.selection.primary")
	l.cursor = t.Style("ui.cursor")
	if l.cursor == (term.Style{}) {
		l.cursor.Attrs = term.Reverse // it has to show somehow
	}
	l.primaryCursor, l.ownCursor = t.Find("ui.cursor.primary")
	if l.primaryCursor == l.cursor && l.cursor.Bg == 0 {
		// Nothing but reversed, which the terminal's own cursor does better.
		l.ownCursor = false
	}
	l.status, l.statusInactive = over("ui.statusline"), over("ui.statusline.inactive")
	l.separator, l.lines = over("ui.window"), cfg.SplitLines.Size
	if name := cfg.SplitLines.Colour; name != "" {
		// After a change of theme it can be a name that this one does not have.
		if c, ok := l.colour(name); ok {
			l.separator.Fg = c
		}
	}
	l.statusSeparator = over("ui.statusline.separator")
	l.modes = map[editor.Mode]statusColours{}
	section := over("ui.statusline.section") // that of the line, if there is none
	for mode, scope := range map[editor.Mode]string{editor.Normal: "normal", editor.Select: "select", editor.Insert: "insert"} {
		l.modes[mode] = statusColours{t.Style("ui.statusline." + scope).Over(l.status), section, l.status}
	}
	l.message, l.err, l.prompt = l.text, over("error"), over("ui.prompt")
	l.menu = over("ui.menu")
	l.active = l.text
	if st, ok := t.Find("special"); ok {
		l.active.Fg = cmp.Or(st.Fg, l.text.Fg)
	}
	l.active.Attrs |= term.Bold
	l.active.Underline = term.LineUnderline
	l.menuChosen = t.Style("ui.menu.selected").Over(l.menu)
	if l.menuChosen == l.menu || l.menu.Attrs&term.Reverse != 0 {
		l.menuChosen.Attrs ^= term.Reverse // or it could not be told apart
	}
	// A picker has the background of text, for the preview to look as the
	// file will. The style for the chosen row is made for that, if there is
	// one, where that of a menu might not show.
	l.picked = over("ui.text.focus")
	if l.picked.Bg == l.text.Bg {
		l.picked = t.Style("ui.menu.selected").Over(l.text)
	}
	if l.picked.Bg == l.text.Bg {
		l.picked = l.text
		l.picked.Attrs ^= term.Reverse
	}
	// What themes have for the line of the cursor can hardly be seen in most of
	// them, so it is a fainter selection.
	sel := cmp.Or(t.Style("ui.selection").Bg, t.Style("ui.selection.primary").Bg)
	l.revealed = cmp.Or(sel, l.picked.Bg)
	if c, ok := mix(l.text.Bg, sel, 65); ok && apart(l.text.Bg, c) >= 18 {
		l.revealed = c
	}
	l.match = t.Style("special")
	l.match.Bg = 0
	l.match.Attrs |= term.Bold
	// own returns a style that is for the scope itself.
	own := func(scope string, otherwise term.Style) term.Style {
		parent := scope[:strings.LastIndexByte(scope, '.')]
		if s, ok := t.Find(scope); ok && s != t.Style(parent) {
			return s.Over(l.text)
		}
		return otherwise
	}
	l.searched = l.searchedStyle()
	l.border = own("ui.picker.border", l.text)
	// Labels are read amid text of every colour, so they need one that hardly
	// any of it has.
	l.label = term.Style{Fg: l.err.Fg, Attrs: term.Bold}.Over(l.text)
	l.label = own("ui.virtual.jump-label", l.label)
	// Without styles of its own the buffer line looks as the status line.
	l.tab, l.tabFill, l.tabActive = own("ui.bufferline", l.statusInactive), l.status, l.status
	l.tabActive.Attrs |= term.Bold
	if l.tab != l.statusInactive {
		l.tabFill, l.tabActive = own("ui.bufferline.background", l.tab), own("ui.bufferline.active", l.tab)
		if l.tabActive == l.tab {
			l.tabActive.Attrs ^= term.Bold // or it could not be told apart
		}
	}
	l.tabSeparator = l.tab
	if l.tab.Bg == l.status.Bg {
		l.tabSeparator = l.statusSeparator
	}
	// Themes made for other editors have none for marks, but those are letters
	// to go to as well.
	l.mark = own("ui.gutter.mark", l.label)
	l.added, l.removed = term.Style{Fg: term.Palette(2)}, term.Style{Fg: term.Palette(1)}
	if s, ok := t.Find("diff.plus"); ok {
		l.added = s
	}
	if s, ok := t.Find("diff.minus"); ok {
		l.removed = s
	}
	l.added, l.removed = l.added.Over(l.text), l.removed.Over(l.text)
	l.git = cfg.Git
	for kind, c := range map[editor.GitKind]struct {
		scopes []string
		own    uint8
	}{
		editor.GitAdded:   {[]string{"diff.plus.gutter", "diff.plus"}, 2},
		editor.GitChanged: {[]string{"diff.delta.gutter", "diff.delta"}, 3},
		editor.GitDeleted: {[]string{"diff.minus.gutter", "diff.minus"}, 1},
	} {
		// Only the colour: some have a background, which is for whole lines.
		fg := term.Palette(c.own)
		for _, scope := range slices.Backward(c.scopes) {
			if s, ok := t.Find(scope); ok && s.Fg != 0 {
				fg = s.Fg
			}
		}
		plain := term.Style{Fg: fg}.Over(l.text)
		dim := plain
		if c, ok := mix(fg, l.text.Bg, 55); ok {
			dim.Fg = c
		} else {
			dim.Attrs |= term.Dim
		}
		l.changes[kind] = [2]term.Style{plain, dim}
	}
	for kind, git := range map[editor.DiffKind]editor.GitKind{editor.DiffAdded: editor.GitAdded, editor.DiffRemoved: editor.GitDeleted} {
		d := differing{sign: l.changes[git][0]}
		d.line, d.tinted = mix(d.sign.Fg, l.text.Bg, 80)
		d.other, _ = mix(d.sign.Fg, l.text.Bg, 58)
		l.differs[kind] = d
	}
	theirs := l.severities[lsp.Info].plain
	if theirs.Fg == l.changes[editor.GitAdded][0].Fg {
		theirs.Fg = term.Palette(4) // or the two could not be told apart
	}
	for part, sign := range map[editor.ConflictPart]term.Style{
		editor.ConflictMark: l.number, editor.ConflictOurs: l.changes[editor.GitAdded][0], editor.ConflictBase: l.number, editor.ConflictTheirs: theirs,
	} {
		d := differing{sign: sign}
		d.line, d.tinted = mix(sign.Fg, l.text.Bg, 80)
		l.conflicts[part] = d
	}
	l.filler = l.number
	if c, ok := mix(l.number.Fg, l.text.Bg, 50); ok {
		l.filler.Fg = c
	}
	return l
}

// differing is how lines look that differ from what they are compared to.
type differing struct {
	sign        term.Style
	line, other term.Color // behind the line, and behind what is another in it
	tinted      bool       // whether there are such colours, which some terminals do not tell
}

// conflictSigns are what the gutter has for the parts of a conflict, as in its marks.
var conflictSigns = [...]string{editor.ConflictMark: " ", editor.ConflictOurs: "<", editor.ConflictBase: "|", editor.ConflictTheirs: ">"}

// part returns the style for what is another in a line.
func (d differing) part(st, plain term.Style) term.Style {
	if !d.tinted {
		st.Underline = term.LineUnderline
	} else if st.Bg == plain.Bg {
		st.Bg = d.other
	}
	return st
}

// behind colours the rest of the row.
func (d differing) behind(s *term.Screen, l *look, v *editor.View, y int) {
	if !d.tinted {
		return
	}
	for x := v.X + v.Gutter; x < v.X+v.W; x++ {
		s.Restyle(x, y, func(st term.Style) term.Style {
			if st.Bg == l.text.Bg {
				st.Bg = d.line
			}
			return st
		})
	}
}

// styles returns the style of each byte in a part of a document.
func (l *look) styles(d *editor.Document, from, to int, found []editor.Diagnostic) []term.Style {
	out := make([]term.Style, to-from)
	for i := range out {
		out[i] = l.text
	}
	spans := d.Highlights(from, to)
	for _, s := range l.todo.Mark(d, spans, from, to) {
		style, ok := l.scope(s.Scope)
		for i := s.From - from; ok && i < s.To-from; i++ {
			if s.Scope == "none" {
				out[i] = l.text // as outside what it is in
			} else {
				out[i] = style.Over(out[i])
			}
		}
	}
	if len(l.rainbow) > 0 {
		for _, b := range d.Brackets(spans, from, to) {
			out[b.At-from] = l.rainbow[b.Depth%len(l.rainbow)].Over(out[b.At-from])
		}
	}
	if l.found.Underline {
		for _, f := range found {
			if f.From >= to || f.To <= from {
				continue
			}
			style := l.severities[f.Severity].under
			for _, tag := range []struct {
				set   bool
				scope string
			}{{f.Unnecessary, "diagnostic.unnecessary"}, {f.Deprecated, "diagnostic.deprecated"}} {
				if s, ok := l.theme.Find(tag.scope); ok && tag.set && s != l.theme.Style("diagnostic") {
					style = style.Over(s)
				}
			}
			for i := max(f.From-from, 0); i < min(f.To, to)-from; i++ {
				out[i] = style.Over(out[i])
			}
		}
	}
	return out
}

// foundInSight returns what was found in the text that a view shows, or in what is folded
// there. It can be a hundred thousand things in a whole file.
func foundInSight(v *editor.View, rows []editor.TextRow) []editor.Diagnostic {
	all, t := v.Doc().Diagnostics(), v.Doc().Text()
	if len(all) == 0 || len(rows) == 0 {
		return nil
	}
	first, last := min(rows[0].Line, t.Lines()-1), min(rows[len(rows)-1].Line, t.Lines()-1)
	from, to := t.LineStart(first), t.LineStart(last+v.Hidden(last)+1)
	var out []editor.Diagnostic
	for i := range all { // they are in order
		if f := &all[i]; f.From >= to && to < t.Len() {
			break
		} else if f.To >= from {
			out = append(out, *f)
		}
	}
	return out
}

// foundInLine is what was found in a line: the worst of it, and how much there is.
type foundInLine struct {
	worst editor.Diagnostic
	count int
}

// byLine returns what was found by the line that it starts in, of a list in order.
func byLine(t text.Rope, found []editor.Diagnostic) map[int]foundInLine {
	out := map[int]foundInLine{}
	for i := 0; i < len(found); {
		line := t.Line(found[i].From)
		end := t.LineStart(line + 1)
		o := foundInLine{worst: found[i]}
		for ; i < len(found) && (found[i].From < end || line == t.Lines()-1); i++ {
			o.count++
			if found[i].Severity < o.worst.Severity {
				o.worst = found[i]
			}
		}
		out[line] = o
	}
	return out
}

// worstLast returns what was found with the worst at the end, for it to be
// drawn over the rest.
func worstLast(list []editor.Diagnostic) []editor.Diagnostic {
	out := slices.Clone(list)
	slices.SortStableFunc(out, func(a, b editor.Diagnostic) int { return cmp.Compare(b.Severity, a.Severity) })
	return out
}

// scope returns the style that the theme has for a scope, and whether it has
// one.
func (l *look) scope(name string) (term.Style, bool) {
	s, ok := l.scopes[name]
	if !ok {
		s.style, s.ok = l.theme.Find(name)
		if name == "directory" {
			// Not each theme has something for these, and then they are to stand out still.
			if s.style, s.ok = l.theme.Find("ui.text.directory"); s.style == l.theme.Style("ui.text") {
				s.style, s.ok = l.theme.Find("function")
			}
		}
		if word, ok := strings.CutPrefix(name, editor.TodoScope); ok {
			s.style, s.ok = l.todoStyle(word), true
		}
		if colour, ok := strings.CutPrefix(name, editor.ColourScope); ok {
			s.style.Fg, s.ok = l.colour(colour)
		}
		s.ok = s.ok || name == "none"
		l.scopes[name] = s
	}
	return s.style, s.ok
}

// colour returns a colour by the name that the settings have for it.
func (l *look) colour(name string) (term.Color, bool) {
	for sev, st := range l.severities {
		if lsp.Severity(sev).String() == name && slices.Contains(config.Messages, name) {
			return st.plain.Fg, true
		}
	}
	c, err := l.theme.Colour(name)
	return c, err == nil
}

// todoStyle returns the style of a word such as TODO.
func (l *look) todoStyle(word string) term.Style {
	c, ok := l.colour(l.todoColours[word])
	if !ok { // after a change of theme it can be a name that this one does not have
		c, _ = l.colour("info")
	}
	return term.Style{Attrs: term.Bold, Fg: c}
}

// draw shows the editor on the screen.
func draw(s *term.Screen, ed *editor.Editor, l *look) {
	s.Clear(l.text)
	w, h := s.Size()
	if w == 0 || h == 0 {
		return
	}
	ed.Resize(w, h-1)
	drawTabs(s, l, ed.Tabs(), w)
	for _, v := range ed.Views() {
		if v.W <= 0 || v.H <= 0 {
			continue // there is no room for it
		}
		if items, chosen := ed.Start(); len(items) > 0 {
			drawStart(s, l, items, chosen, v)
		} else {
			drawText(s, ed, l, v)
		}
		drawGuide(s, ed, l, v)
		if v == ed.View() {
			for _, label := range ed.Labels() {
				s.Text(v.X+v.Gutter+label.X, v.Y+label.Row, v.X+v.W, label.Keys, l.label)
			}
		}
		drawStatus(s, ed, l, v)
	}
	drawLines(s, l, ed.Views(), w, h-1)
	drawMessage(s, ed, l, h-1, w)
	if p := ed.Prompt(); p != nil {
		items, chosen := p.Menu()
		drawMenu(s, l, items, chosen, h-1, w)
	}
	if typed, hints := ed.Hints(); len(hints) > 0 {
		drawHints(s, l, typed, hints, h-2, w) // the last rows have the status and what is typed
	}
	if h := ed.Signature(); h != nil {
		drawHover(s, l, h)
	}
	if c := ed.Completion(); c != nil {
		drawCompletion(s, l, c)
	}
	if h := ed.Hover(); h != nil {
		drawHover(s, l, h)
	}
	if p := ed.Picker(); p != nil {
		drawPicker(s, ed, l, p)
	}
}

// menuRows is the most that a menu covers of the text, which is what a theme
// is judged by.
const menuRows = 10

// drawMenu shows the items in columns above row y. If there are too many, it
// shows as many as fit around the chosen one.
func drawMenu(s *term.Screen, l *look, items []string, chosen, y, w int) {
	rows := min(menuRows, y/2)
	if len(items) == 0 || rows == 0 {
		return
	}
	width := 0
	for _, it := range items {
		width = max(width, text.Width(it)+2)
	}
	width = min(width, w)
	columns := w / width
	rows = min(rows, (len(items)+columns-1)/columns)
	page := rows * columns
	first := max(chosen, 0) / page * page
	s.Fill(0, y-rows, w, rows, l.menu)
	for i := first; i < min(first+page, len(items)); i++ {
		x, row := (i-first)/rows*width, y-rows+(i-first)%rows
		style := l.menu
		if i == chosen {
			style = l.menuChosen
			s.Fill(x, row, width, 1, style)
		}
		s.Text(x+1, row, x+width, items[i], style)
	}
}

func drawText(s *term.Screen, ed *editor.Editor, l *look, v *editor.View) {
	t, sel := v.Doc().Text(), v.Selection()
	mode, primary := editor.Normal, sel.Primary()
	cursor := primary.Cursor(t)
	if v == ed.View() {
		mode = ed.Mode()
		cursor = cursorOf(t, primary, mode == editor.Insert)
	}
	current := t.Line(cursor)
	if v != ed.View() {
		// Only one view has the terminal's cursor. In others the primary one
		// is drawn like the rest.
		cursor = -1
		if !v.Preview {
			primary = edit.Point(-1)
		}
	}
	ranges := sel.Ranges()
	if v.Explorer() {
		ranges, primary = nil, edit.Point(-1) // drawFileRow shows them
	}
	rows := v.TextRows(min(v.Rows(), v.H-1))
	near := foundInSight(v, rows)
	worst, inLines := worstLast(near), byLine(t, near)
	// The styles are those of lines that follow each other, up to a closed fold.
	var styles []term.Style
	from, to := 0, -1
	style := func(i int) {
		row, n := rows[i], 1
		line := row.Line
		for _, r := range rows[i+1:] {
			if r.Line == line+n && line+n < t.Lines() {
				n++
			} else if r.Line != line+n-1 {
				break
			}
		}
		from, to = t.LineStart(line), t.LineStart(line+n)
		if to-from > maxStyled {
			// Only what is in sight, line by line: the rest can be millions of characters.
			if from, to = row.At, row.End; row.First && row.Last {
				from, _ = v.Doc().AtColumn(line, firstColumn(v, line))
				to, _ = v.Doc().AtColumn(line, v.Left()+v.W)
				to = t.NextGrapheme(to)
			}
		}
		styles = l.styles(v.Doc(), from, to, worst)
		if v.Preview {
			return
		}
		for _, u := range ed.Uses(v.Doc()) {
			st := l.uses[0]
			if u.Write {
				st = l.uses[1]
			}
			for i := max(u.From-from, 0); i < min(u.To-from, len(styles)); i++ {
				styles[i] = st.Over(styles[i])
			}
		}
		for _, m := range ed.Matches(v.Doc(), from, to) {
			for i := m.From() - from; i < m.To()-from; i++ {
				styles[i] = l.searched.Over(styles[i])
			}
		}
	}

	// What is in a closed fold shows on its line.
	all, marks := ed.Marks(v.Doc()), map[int]rune{}
	for _, line := range slices.Sorted(maps.Keys(all)) {
		if at := v.Shown(line); marks[at] == 0 {
			marks[at] = all[line]
		}
	}
	found := map[int]lsp.Severity{} // by line
	ends := map[int]lineEnd{}       // after each line
	if l.found.Gutter {
		for line, o := range inLines {
			at := v.Shown(line)
			if have, ok := found[at]; !ok || o.worst.Severity < have {
				found[at] = o.worst.Severity
			}
		}
	}
	for row, r := range rows {
		if r.Filler {
			for x := v.X + v.Gutter; x < v.X+v.W; x++ {
				s.Set(x, v.Y+row, l.git.Filler, l.filler)
			}
			continue
		}
		line, start, end := r.Line, t.LineStart(r.Line), t.LineStart(r.Line+1)
		if row == 0 || r.End > to {
			style(row)
		}
		empty := line > 0 && start == t.Len() // what follows the last line end
		d, differs := v.Differs(line)
		if differs {
			for _, p := range d.Parts {
				for i := max(p.From(), from); i < min(p.To(), end, to); i++ {
					styles[i-from] = l.differs[d.Kind].part(styles[i-from], l.text)
				}
			}
		}
		part := v.ConflictAt(line)
		if differs {
			part = 0 // its own colours say more there
		}
		if part == editor.ConflictMark {
			for i := max(start, from); i < min(end, to); i++ {
				styles[i-from] = l.number
			}
		}
		if v.Gutter > 0 && !empty && r.First {
			away := 0
			if !v.Preview { // or there is nothing to count from
				away = v.Away(line, current)
			}
			if v.Numbered() {
				drawNumber(s, l, v.X+v.Gutter, v.Y+row, line, away)
			}
			c, changed := v.Doc().GitChange(line, line+v.Hidden(line))
			if differs {
				st := l.differs[d.Kind].sign
				if changed && c.Staged {
					st = l.changes[c.Kind][1]
				}
				s.Set(v.X+v.Gutter-1, v.Y+row, map[editor.DiffKind]string{editor.DiffAdded: "+", editor.DiffRemoved: "-"}[d.Kind], st)
			} else if part != 0 {
				// Not only by colour, as some terminals have few and some people see few.
				s.Set(v.X+v.Gutter-1, v.Y+row, conflictSigns[part], l.conflicts[part].sign)
			} else if changed && l.git.Gutter && !v.Preview {
				style := l.changes[c.Kind][0]
				if c.Staged {
					style = l.changes[c.Kind][1]
				}
				s.Set(v.X+v.Gutter-1, v.Y+row, map[editor.GitKind]string{editor.GitAdded: l.git.Added, editor.GitChanged: l.git.Changed, editor.GitDeleted: l.git.Deleted}[c.Kind], style)
			}
			if name, ok := marks[line]; ok {
				// It shows what was found as well, by its colour.
				style := l.mark
				if sev := found[line]; sev != 0 {
					style = l.severities[sev].plain
				}
				drawMark(s, v.X, v.Y+row, name, style)
			} else if sev := found[line]; sev != 0 {
				s.Set(v.X, v.Y+row, l.severities[sev].symbol, l.severities[sev].plain)
			}
		}
		// Past the line's end is drawn too, since a cursor can be there.
		for len(ranges) > 0 && ranges[0].To() < start {
			ranges = ranges[1:]
		}
		hints := v.Doc().InlayHints(start, t.LineEnd(line))
		for r.At > start && len(hints) > 0 && hints[0].At < r.At {
			hints = hints[1:]
		}
		x0 := v.X + v.Gutter
		shown := lineView{t, r.At, end, r.Left, x0, x0 + r.Width, v.Y + row, styles, from, hints, v.Doc().TabWidth(), r.Col, r.Shift}
		if r.First && r.Left > maxSkipped {
			shown.skip(v.Doc(), line)
		}
		x := drawLine(s, l, shown, ranges, primary, cursor, mode)
		if differs {
			l.differs[d.Kind].behind(s, l, v, v.Y+row)
		} else if part > editor.ConflictMark {
			l.conflicts[part].behind(s, l, v, v.Y+row)
		}
		if v.Explorer() {
			drawFileRow(s, l, v, v.Y+row, line)
		} else if l.guides.Show && r.First {
			drawGuides(s, l, v, row, indentOf(t, line, v.Doc().TabWidth()))
		}
		if n := v.Hidden(line); n > 0 && r.Last {
			x = drawFolded(s, l, v, v.Y+row, x, line, n, cursor)
		}
		if r.Last {
			ends[line] = lineEnd{x, v.Y + row}
		}
		if v.Reveal && line == t.Line(sel.Primary().From()) {
			drawRevealed(s, l, v, v.Y+row)
		}
	}
	if l.rulers.Show && !v.Preview && !v.Explorer() {
		drawRulers(s, l, v)
	}
	if l.found.Inline != config.InlineNever && !v.Preview {
		drawInline(s, l, v, inLines, ends, t.Line(max(cursorOf(t, v.Selection().Primary(), mode == editor.Insert), 0)), mode == editor.Insert)
	}
}

// drawFileRow shows what git has to say at the right of a row of the explorer, also over a
// name that is too long. Rows that something would be done with have their names underlined,
// and no colour behind them: icons can be wider than their column, and it would cut them.
func drawFileRow(s *term.Screen, l *look, v *editor.View, y, line int) {
	end, t := v.X+v.W, v.Doc().Text()
	if at, chosen := v.FileName(line); chosen {
		from := v.Doc().Column(at) - v.Left()
		to := v.Doc().Column(t.LineEnd(line)) - v.Left()
		for x := max(v.X+from, v.X); x < min(v.X+to, end); x++ {
			s.Restyle(x, y, func(st term.Style) term.Style {
				st.Underline = term.LineUnderline
				st.Attrs |= term.Bold
				return st
			})
		}
	}
	signs := v.FileSigns(line)
	if x := end - len(signs) - 2; len(signs) > 0 && x > v.X {
		s.Fill(x, y, end-x, 1, l.text)
		for i, sign := range signs {
			st := l.severities[lsp.Error].plain
			if sign.Kind != 0 {
				st = l.changes[sign.Kind][btoi(sign.Staged)]
			}
			s.Set(x+1+i, y, sign.Text, st)
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// drawFolded says after a line how many it stands for, and returns the column that
// this ends before. It goes over the end of a line that leaves no room for it, or nothing would
// tell that some are missing.
func drawFolded(s *term.Screen, l *look, v *editor.View, y, x, line, n, cursor int) int {
	t := v.Doc().Text()
	st := l.text
	st.Fg = l.number.Fg
	rest := edit.Range{Anchor: t.LineEnd(line), Head: t.LineEnd(line + n)}
	for i, r := range v.Selection().Ranges() {
		if r.From() <= rest.From() && r.To() >= rest.To() {
			over := l.selected
			if i == v.Selection().PrimaryIndex() {
				over = l.primarySelected
			}
			st = over.Over(st)
		}
	}
	x++
	if x < v.X+v.Gutter {
		return x // it is scrolled out of sight
	}
	sign := fmt.Sprintf("%s %d lines", l.foldSymbol, n+1)
	if last := v.X + v.W - text.Width(sign); x > last {
		if x = max(last, v.X+v.Gutter); x > v.X+v.Gutter {
			s.Set(x-1, y, " ", l.text)
		}
	}
	// The cursor of a selection that ends in there has no other place to be.
	if cursor >= 0 && t.Line(cursor) != line && v.Shown(t.Line(cursor)) == line && x < v.X+v.W {
		s.SetCursor(term.Cursor{X: x, Y: y, Shape: l.shapes[editor.Normal]})
	}
	return s.Text(x, y, v.X+v.W, sign, st)
}

// drawRevealed puts a colour behind all of a row of text, but for what has one.
func drawRevealed(s *term.Screen, l *look, v *editor.View, y int) {
	for x := v.X + v.Gutter; x < v.X+v.W; x++ {
		s.Restyle(x, y, func(st term.Style) term.Style {
			switch st.Bg {
			case l.text.Bg:
				st.Bg = l.revealed
			case l.revealed:
				st.Underline = term.LineUnderline // what is selected has the same one
			}
			return st
		})
	}
}

// lineEnd is where on the screen a line ends.
type lineEnd struct{ x, y int }

// drawInline shows what was found in a line after its text: the worst of it, and
// how much more there is.
func drawInline(s *term.Screen, l *look, v *editor.View, found map[int]foundInLine, ends map[int]lineEnd, current int, insert bool) {
	for line, o := range found {
		f := o.worst
		end, ok := ends[line]
		// While a line is being typed, what is wrong with it is rarely news.
		if !ok || line == current && insert || line != current && l.found.Inline == config.InlineCursor {
			continue
		}
		x := end.x + 2
		more := ""
		if n := o.count - 1; n > 0 {
			more = fmt.Sprintf(" (+%d)", n)
		}
		style := l.severities[f.Severity]
		room := v.X + v.W - x - text.Width(style.symbol+" "+more)
		if x < v.X+v.Gutter || room < minInline {
			continue // the last line of the screen still has it
		}
		s.Text(x, end.y, v.X+v.W, style.symbol+" "+fit(f.Text(), room)+more, style.plain)
	}
}

// minInline is the least number of columns for a message that says anything.
const minInline = 8

// drawNumber shows how many rows away the cursor is, or the number of the line if it
// is there or if that is to show for all.
func drawNumber(s *term.Screen, l *look, x0, y, line, away int) {
	n, style := away, l.number
	if n < 0 {
		n = -n
	}
	if n == 0 {
		style = l.currentNumber
	}
	if n == 0 || l.absolute {
		n = line + 1
	}
	num := strconv.Itoa(n)
	s.Text(x0-1-len(num), y, x0, num, style)
}

// drawMark shows a mark in the first column, which line numbers leave free.
func drawMark(s *term.Screen, x, y int, name rune, style term.Style) {
	mark := string(name)
	if text.Width(mark) != 1 {
		mark = "•" // there is no room for it
	}
	s.Set(x, y, mark, style)
}

// Variables for a test to compare with how it is without them.
var (
	// maxStyled is how much text is coloured at once, also where most of it is out of
	// sight at the ends of lines.
	maxStyled = 1 << 16
	// maxSkipped is how many columns out of sight at the left are gone through one by one.
	maxSkipped = 200
)

// hintsWidth returns how much room hints take up.
func hintsWidth(hints []editor.InlayHint) (n int) {
	for _, h := range hints {
		n += h.Width
	}
	return n
}

// firstColumn returns a column of the text that is the first in sight, or a bit before
// that if there are hints in the line.
func firstColumn(v *editor.View, line int) int {
	t := v.Doc().Text()
	return max(v.Left()-hintsWidth(v.Doc().InlayHints(t.LineStart(line), t.LineEnd(line))), 0)
}

// lineView is a line of text and where on the screen it goes.
type lineView struct {
	t          text.Rope
	start, end int          // with its line ending
	left       int          // the first display column shown
	x0, x1, y  int          // the columns it has, up to x1, and the row
	styles     []term.Style // of each byte in sight
	styled     int          // where those begin
	hints      []editor.InlayHint
	tab        int // how wide tabs are
	col, shift int // the column that start has without hints, and what those before take up
}

// skip has the line begin near the first column in sight, for the rest not to be gone through.
func (l *lineView) skip(d *editor.Document, line int) {
	l.start, l.col = d.AtColumn(line, max(l.left-hintsWidth(l.hints), 0))
	for ; len(l.hints) > 0 && l.hints[0].At < l.start; l.hints = l.hints[1:] {
		l.shift += l.hints[0].Width
	}
}

// drawLine returns the column on the screen that the line ends before.
func drawLine(s *term.Screen, look *look, l lineView, ranges []edit.Range, primary edit.Range, cursor int, mode editor.Mode) int {
	insert, shape := mode == editor.Insert, look.shapes[mode]
	at, col, shift := l.start, l.col, l.shift // shift is what the hints so far take up
	for {
		// What is typed goes before a hint on what is there already, so that is
		// where the cursor shows.
		before := -1
		for ; len(l.hints) > 0 && l.hints[0].At <= at; l.hints = l.hints[1:] {
			h := l.hints[0]
			x := l.x0 + col + shift - l.left
			if insert && !h.Ahead && before < 0 {
				before = x
			}
			style := look.inlays[min(max(h.Kind, 0), lsp.InlayParameter)]
			if c := h.Colour; c != nil {
				h.Text, style = look.preview+" ", look.text
				style.Fg = term.RGB(c.On(look.text.Bg.RGB()))
			}
			drawInlay(s, h, x, l, style)
			shift += h.Width
		}
		x := l.x0 + col + shift - l.left
		if x >= l.x1 {
			return x
		}
		next := at
		if at < l.end {
			next = l.t.NextGrapheme(at)
		}
		// A cursor can be within a character, as what is typed before an accent is one with it.
		here := func(cursor int) bool { return at == cursor || at < cursor && cursor < next }
		style, over := look.text, term.Style{}
		if at < l.end {
			if i := at - l.styled; i >= 0 && i < len(l.styles) {
				style = l.styles[i]
			}
		}
		for len(ranges) > 0 && ranges[0].To() < at {
			ranges = ranges[1:]
		}
		isCursor := false // one that is drawn, and not the terminal's
		for _, r := range ranges {
			if r.From() > at && r.From() >= next {
				break
			}
			if at < r.To() && !r.Empty() {
				over = look.selected
				if r == primary {
					over = look.primarySelected
				}
			}
			if r != primary && here(cursorOf(l.t, r, insert)) {
				over, isCursor = look.cursor, true
				break
			}
		}
		if here(cursor) && x >= l.x0 {
			if shape == term.BlockCursor && look.ownCursor {
				over, isCursor = look.primaryCursor, true
			} else {
				if before >= l.x0 {
					x = before
				}
				s.SetCursor(term.Cursor{X: x, Y: l.y, Shape: shape})
			}
		}
		marked := over != term.Style{}
		style = over.Over(style)
		if at >= l.end {
			if marked && x >= l.x0 {
				s.Set(x, l.y, " ", style) // a cursor at the end of the text
			}
			return x
		}
		g := l.t.Text(at, next)
		width := editor.CellWidth(g, col, l.tab)
		switch g {
		case "\n", "\r\n":
			if x >= l.x0 && marked {
				s.Set(x, l.y, " ", style)
			}
			return x
		case "\t":
			for i := max(x, l.x0); i < min(x+width, l.x1); i++ {
				st := style
				if i > x && isCursor {
					st = look.selected.Over(look.text) // the cursor is one cell, not the whole tab
				}
				if i == x && look.tabSymbol != "" {
					st.Fg = look.whitespace
					s.Set(i, l.y, look.tabSymbol, st)
					continue
				}
				s.Set(i, l.y, " ", st)
			}
		default:
			if x+width > l.x1 {
				s.Fill(max(x, l.x0), l.y, l.x1-max(x, l.x0), 1, style) // half of it would not fit
			} else if x >= l.x0 {
				s.Set(x, l.y, g, style)
			} else if x+width > l.x0 {
				s.Fill(l.x0, l.y, x+width-l.x0, 1, style)
			}
		}
		col += width
		at = next
	}
}

// usesOf returns how to show where a name is used. Few themes have a style for
// it, so it is a fainter selection: it comes by itself, and is not to be taken for
// one.
func usesOf(t *config.Theme, text term.Style) (out [2]term.Style) {
	sel := t.Style("ui.selection").Bg
	if sel == 0 {
		sel = t.Style("ui.selection.primary").Bg
	}
	for i, part := range []int{50, 75} {
		out[i].Underline = term.LineUnderline
		// The selection itself can hardly be seen in some themes, and then it takes more.
		for part < 400 && apart(text.Bg, mixed(text.Bg, sel, part)) < []int{24, 36}[i] {
			part += 5
		}
		if c, ok := mix(text.Bg, sel, part); ok {
			out[i] = term.Style{Bg: c}
		}
	}
	if s, ok := t.Find("ui.highlight.symbol"); ok && s != t.Style("ui.highlight") {
		out = [2]term.Style{s, s}
		if s, ok := t.Find("ui.highlight.symbol.write"); ok {
			out[1] = s
		}
	}
	return out
}

// mix returns a colour so many percent of the way from one to another, if both are
// known and differ.
func mix(a, b term.Color, percent int) (term.Color, bool) {
	r1, g1, b1, ok := a.RGB()
	r2, g2, b2, ok2 := b.RGB()
	if !ok || !ok2 || a == b {
		return 0, false
	}
	m := func(x, y uint8) uint8 { return uint8(min(max(int(x)+(int(y)-int(x))*percent/100, 0), 255)) }
	return term.RGB(m(r1, r2), m(g1, g2), m(b1, b2)), true
}

// mixed is mix for where it does not matter if there is no such colour.
func mixed(a, b term.Color, percent int) term.Color {
	c, _ := mix(a, b, percent)
	return c
}

// searchedStyle returns how to mark what matches a search. It has a colour behind it that is
// neither to be missed nor to be taken for a selection.
func (l *look) searchedStyle() term.Style {
	best, most := term.Style{Fg: term.Palette(0), Bg: term.Palette(3)}, 0
	for _, sev := range []lsp.Severity{lsp.Warning, lsp.Info, lsp.Hint, lsp.Error} {
		c, ok := mix(l.text.Bg, l.severities[sev].plain.Fg, 45)
		if !ok {
			continue
		}
		least := apart(c, l.text.Bg)
		for _, s := range []term.Style{l.selected, l.primarySelected} {
			if s.Bg != 0 {
				least = min(least, apart(c, s.Bg))
			}
		}
		if least > most {
			best, most = term.Style{Bg: c}, least
		}
		if least >= 40 {
			break
		}
	}
	return best
}

// apart returns how much two colours differ in what they differ most in, red, green
// or blue.
func apart(a, b term.Color) int {
	r1, g1, b1, _ := a.RGB()
	r2, g2, b2, _ := b.RGB()
	d := func(x, y uint8) int { return int(max(x, y) - min(x, y)) }
	return max(d(r1, r2), d(g1, g2), d(b1, b2))
}

// drawInlay shows as much of a hint as is in view.
func drawInlay(s *term.Screen, h editor.InlayHint, x int, l lineView, style term.Style) {
	t := text.New(h.Text)
	for at := 0; at < t.Len() && x < l.x1; {
		next := t.NextGrapheme(at)
		g := t.Text(at, next)
		w := text.Width(g)
		if x >= l.x0 && x+w <= l.x1 {
			s.Set(x, l.y, g, style)
		}
		x, at = x+w, next
	}
}

func cursorOf(t text.Rope, r edit.Range, insert bool) int {
	if insert {
		return r.Head
	}
	return r.Cursor(t)
}

// inSight cuts off the start of a line that is typed in if it is too long for the cursor to be
// among its first w columns. It goes back from there, as a whole file can have been pasted.
func inSight(line string, at, w int) (string, int) {
	t, from := text.New(line), at
	for used := 0; from > 0; {
		start := t.PrevGrapheme(from)
		if used += term.TextWidth(line[start:from]); used >= w {
			break
		}
		from = start
	}
	return line[from:], at - from
}

func drawMessage(s *term.Screen, ed *editor.Editor, l *look, y, w int) {
	if p := ed.Prompt(); p != nil {
		line, at := p.Line()
		x := s.Text(0, y, w, p.Label, l.prompt)
		line, at = inSight(line, at, w-x)
		s.Text(x, y, w, line, l.message)
		s.SetCursor(term.Cursor{X: x + term.TextWidth(line[:at]), Y: y, Shape: term.BarCursor})
		return
	}
	msg, isErr := ed.Status()
	style := l.message
	if f, ok := ed.DiagnosticHere(); ok && msg == "" && l.found.Message {
		msg, style = f.Text(), l.severities[f.Severity].plain
	}
	if isErr {
		style = l.err
	}
	s.Text(0, y, w, msg, style)
}

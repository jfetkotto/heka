package editor

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/hexdump"
	"github.com/jfetkotto/heka/internal/state"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/text"
)

// notInHex are the commands that are about lines or words of a text, or about what git or
// a language server knows of it.
var notInHex = map[string]bool{
	"join_selections": true, "indent": true, "unindent": true, "toggle_comments": true,
	"surround_add": true, "surround_replace": true, "surround_delete": true,
	"increment": true, "decrement": true, "format_selections": true, "mark_fold": true,
	"rotate_contents_forward": true, "rotate_contents_backward": true,
	"stage_hunk": true, "unstage_hunk": true, "reset_hunk": true,
	"write_colour": true, "rename_symbol": true, "completion": true, "blame_line": true,
}

// offsetWidth returns how long the offset of a line is, also in a dump that is not laid out.
func (h *hexView) offsetWidth(t text.Rope, line int) int {
	offset, _, _ := h.layout.Split(t.Text(t.LineStart(line), t.LineEnd(line)))
	return len(offset)
}

// parts returns a range of a dump that is laid out as one for each row, if it begins and
// ends in the same column, for the other column and the offsets between not to be meant.
func (h *hexView) parts(r edit.Range) (out []edit.Range, column hexColumn) {
	if r.Empty() || !h.since.Empty() {
		return []edit.Range{r}, offsetColumn
	}
	a, b := h.where(r.From()), h.where(r.To()-1)
	first, last := h.base.Line(r.From()), h.base.Line(r.To()-1)
	if a.column != b.column || a.column == offsetColumn {
		return []edit.Range{r}, offsetColumn
	}
	for row := first; row <= last && row < h.rows(); row++ {
		start, offset, n := h.row(row)
		from, to := start+offset, start+offset+h.layout.HexWidth(n)
		if a.column == textColumn {
			from, to = to+2, to+2+n
		}
		if from, to = max(from, r.From()), min(to, r.To()); from < to {
			out = append(out, edit.Range{Anchor: from, Head: to})
		}
	}
	return out, a.column
}

// yanked returns what a range of a dump has in it: the digits, or in the text the bytes, for
// those that are shown as dots to be the same when they are pasted.
func (h *hexView) yanked(t text.Rope, r edit.Range) string {
	parts, column := h.parts(r)
	var out []string
	for _, p := range parts {
		if column == textColumn {
			at := h.where(p.From()).at
			out = append(out, string(h.data[at:at+p.Len()]))
			continue
		}
		out = append(out, t.Text(p.From(), p.To()))
	}
	if column == textColumn {
		return strings.Join(out, "")
	}
	return strings.Join(out, " ")
}

// deleteBytes deletes the selection. If something is to be typed in its place, whole rows
// leave one to type in.
func (e *Editor) deleteBytes(replace bool) {
	v := e.view
	h, t := v.doc.hex, v.doc.text
	var changes []edit.Change
	starts := make([]int, 0, v.sel.Len())
	for _, r := range v.sel.Ranges() {
		parts, _ := h.parts(r)
		from := r.From()
		for i, p := range parts {
			a, b := p.From(), p.To()
			if replace && i == 0 {
				line := t.Line(a)
				a = min(max(a, t.LineStart(line)+h.offsetWidth(t, line)), b)
				if b > a && t.Byte(b-1) == '\n' {
					b--
				}
				from = a
			}
			changes = append(changes, edit.Change{From: a, To: b})
		}
		starts = append(starts, from)
	}
	c, err := edit.NewChangeSet(t.Len(), changes...)
	if err != nil {
		e.fail(err)
		return
	}
	after := make([]edit.Range, len(starts))
	for i, p := range starts {
		after[i] = edit.Point(c.MapPos(p, edit.Before))
	}
	e.apply(c, edit.Select(v.sel.PrimaryIndex(), after...))
}

// mapBytes changes each digit that is selected, or each character of the text. exactly is
// set if a character is to stand for itself: otherwise a dot that stays one is still the
// byte that it stands for.
func (e *Editor) mapBytes(f func(string) string, exactly bool) {
	v := e.view
	h, t := v.doc.hex, v.doc.text
	e.mode = Normal
	if !h.since.Empty() {
		e.fail(h.bad)
		return
	}
	var changes []edit.Change
	for _, r := range v.sel.Ranges() {
		column := h.where(r.From()).column
		if column == offsetColumn {
			column = digitColumn
		}
		for row := h.base.Line(r.From()); row < h.rows() && h.base.LineStart(row) < r.To(); row++ {
			start, offset, n := h.row(row)
			start += offset
			line := t.Text(start, start+h.layout.TextAt(n, n))
			for _, p := range h.characters(n, column) {
				at := start + p
				if at < r.From() || at >= r.To() {
					continue
				}
				s := line[p : p+1]
				to := f(s)
				if column == digitColumn && (len(to) != 1 || !hexdump.IsDigit(rune(to[0]))) {
					e.fail(fmt.Errorf("%s is not a hex digit: g x goes to the text", strings.TrimSpace(to)))
					return
				}
				if to != s || exactly && column == textColumn {
					changes = append(changes, edit.Change{From: at, To: at + 1, Text: to})
				}
			}
		}
	}
	e.changeLines(changes)
}

// characters returns where a row of n bytes has the digits of them, or their text, in order and
// counted from its first digit. All rows but the last have the same, which is kept.
func (h *hexView) characters(n int, column hexColumn) []int {
	key := [2]int{n, int(column)}
	if out, ok := h.places[key]; ok {
		return out
	}
	var out []int
	for i := range n {
		if column == textColumn {
			out = append(out, h.layout.TextAt(i, n))
		} else {
			out = append(out, h.layout.HexAt(i), h.layout.HexAt(i)+1)
		}
	}
	slices.Sort(out) // in little-endian groups the first byte is the last
	if h.places == nil {
		h.places = map[[2]int][]int{}
	}
	h.places[key] = out
	return out
}

// addToRow begins to type after the last byte of a row, or before the first, in the column
// that the cursor is in.
func (e *Editor) addToRow(before bool) {
	h := e.view.doc.hex
	if !h.since.Empty() {
		e.fail(h.bad)
		return
	}
	e.transform(func(t text.Rope, r edit.Range) edit.Range {
		at := r.Cursor(t)
		row := h.base.Line(at)
		start, offset, n := h.row(row)
		from, to := start+offset, start+offset+h.layout.HexWidth(n)
		if h.where(at).column == textColumn {
			from, to = to+2, to+2+n
		}
		switch {
		case n == 0:
			return edit.Point(start)
		case before:
			return edit.Point(from)
		}
		return edit.Point(to)
	})
	e.mode = Insert
}

// spans returns the colours of a part of a dump.
func (h *hexView) spans(t text.Rope, from, to int) (out []syntax.Span) {
	add := func(a, b int, scope string) {
		if n := len(out); n > 0 && out[n-1].To == a && out[n-1].Scope == scope {
			out[n-1].To = min(b, to)
			return
		}
		if a, b = max(a, from), min(b, to); a < b {
			out = append(out, syntax.Span{From: a, To: b, Scope: scope})
		}
	}
	for line := t.Line(from); line < t.Lines(); line++ {
		start := t.LineStart(line)
		if start >= to {
			break
		}
		row := t.Text(start, t.LineEnd(line))
		offset, hex, chars := h.layout.Split(row)
		add(start, start+len(offset), "comment")
		at := start + len(offset)
		for i := 0; i < len(hex); {
			c, n := utf8.DecodeRuneInString(hex[i:])
			if c != ' ' && c != '\t' { // as any can be typed or pasted among the digits
				scope := "error"
				if hexdump.IsDigit(c) && i+1 < len(hex) && hexdump.IsDigit(rune(hex[i+1])) {
					n, scope = 2, scopeOfDigits(hex[i:i+2])
				}
				add(at+i, at+i+n, scope)
			}
			i += n
		}
		at += len(hex)
		if gap := min(2, len(chars)); gap == 2 {
			b, err := h.layout.Digits(hex)
			for i := gap; i < len(chars); i++ {
				scope := "string"
				if err == nil && i-gap < len(b) && hexdump.Shown(b[i-gap]) != b[i-gap] {
					scope = "comment"
				}
				add(at+i, at+i+1, scope)
			}
		}
	}
	return out
}

// scopeOfDigits returns the scope of the two digits of a byte.
func scopeOfDigits(s string) string {
	b, _ := hexdump.Default.Digits(s)
	switch {
	case b[0] == 0:
		return "comment"
	case hexdump.Shown(b[0]) == b[0]:
		return "string"
	}
	return "constant.numeric"
}

// inHexIfNotText shows a file that was just opened in hex, if there is no use in reading it.
func (e *Editor) inHexIfNotText(d *Document) {
	if notText(d.text) && d.disk.size <= int64(hexLimit) {
		e.fail(e.showHex(d, e.lastHexLayout(d)))
	}
}

// replaceBytes is replaceText for a document in hex.
func (e *Editor) replaceBytes(d, fresh *Document) error {
	data, err := fresh.encoding.Encode(fresh.text.String())
	if err != nil {
		return err
	}
	h := d.hex
	if err := e.hexDone(d); err != nil { // what is there now goes, but undo comes back to it
		if t, ok := d.history.GotoSaved(); ok {
			e.changeDoc(d, t.Changes)
		}
		if !h.reread(d.text) {
			return err
		}
	}
	if len(data) > hexLimit {
		return fmt.Errorf("%s is too large to show in hex now", d.Name())
	}
	dump := h.layout.Dump(0, []byte(data))
	rows, changes := strings.Lines(dump), []edit.Change(nil)
	if len(data) == len(h.data) && !h.stale {
		at := 0
		for row := range rows {
			if h.base.Text(at, at+len(row)) != row {
				changes = append(changes, edit.Change{From: at, To: at + len(row), Text: row})
			}
			at += len(row)
		}
	} else {
		changes = difference(d.text.String(), dump)
	}
	d.history.Checkpoint()
	e.hexChange(d, changes, h.fromDump, func(t text.Rope) { h.setBase(t, []byte(data)) })
	d.history.Checkpoint()
	h.side, _ = e.synced(d)
	h.side.eol, h.side.mixed, h.side.indent, h.side.indented = fresh.eol, fresh.mixed, fresh.indent, fresh.indented
	d.encoding, d.encoded, d.disk, d.diskSum = fresh.encoding, fresh.encoding, fresh.disk, fresh.diskSum
	d.history.MarkSaved()
	h.side.history.MarkSaved()
	return nil
}

// textAt returns where in the text an offset in the dump is, as the text was when it was
// last brought up to date.
func (h *hexView) textAt(d *Document, p int) int {
	if !h.since.Empty() {
		p = h.since.OldPos(p)
	}
	t := h.side.text
	at := textOf(t.String(), d.encoding, h.where(p).at)
	if at >= t.Len() {
		return t.Len()
	}
	return t.PrevGrapheme(t.NextGrapheme(at))
}

// hexFile is file for a document in hex. What is kept is the text with the bytes as they
// are, and never a dump, which nobody could take for one the next time.
func (e *Editor) hexFile(d *Document, full bool) *state.File {
	side, enc := e.synced(d)
	old := d.hex.side.text
	d.hex.side.text = side.text
	at := d.hex.textAt(d, e.selectionIn(d).Primary().Cursor(d.text))
	d.hex.side.text = old
	line := side.text.Line(at)
	f := &state.File{Path: d.path, Time: e.now(), Line: line, Column: at - side.text.LineStart(line)}
	if full {
		f.Full, f.Text, f.Selection, f.History = true, side.text, edit.Select(0, edit.Point(at)), side.history
		keepEncoding(f, enc, switched(&side.history, side.switches, side.history.At(), side.history.Saved(), enc), side.switches)
	}
	return f
}

// xxd is the command that shows a file in hex, or changes how that is laid out.
func (e *Editor) xxd(line string, _ bool) error {
	args, err := splitArgs(line)
	if err != nil {
		return err
	}
	return e.ShowHex(args)
}

// ShowHex shows files in hex, or what is in view if there are none. Before them there can
// be options as xxd has them. Without any it goes back to the text from hex.
func (e *Editor) ShowHex(args []string) error {
	d := e.view.doc
	if len(args) == 1 && args[0] == "-r" {
		if d.hex == nil {
			return errors.New("the file is shown as text already")
		}
		return e.showText(d)
	}
	usual := e.lastHexLayout(&Document{})
	l, files, err := e.lastHexLayout(d).Change(args, usual.Group)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		if d.hex != nil && len(args) == 0 {
			return e.showText(d)
		}
		if c := e.view.compared; c != nil && d.hex != nil {
			for _, x := range c.cols { // or their rows would not have the same bytes
				if err := e.layAs(x.doc, l); err != nil {
					return err
				}
			}
		} else if err := e.showHex(d, l); err != nil {
			return err
		}
		e.say("xxd: %s", l)
		return nil
	}
	if l, _, err = usual.Change(args, usual.Group); err != nil {
		return err
	}
	for _, f := range files {
		path, err := expandPath(f)
		if err != nil {
			return err
		}
		if err := e.Open(path); err != nil {
			return err
		}
		if err := e.showHex(e.view.doc, l); err != nil {
			return err
		}
	}
	return nil
}

// completeXxd returns what the arguments of :xxd could go on as.
func (e *Editor) completeXxd(arg string, paths func(string) (int, []string)) (from int, items []string) {
	from = strings.LastIndexByte(arg, ' ') + 1
	word := arg[from:]
	before := strings.Fields(arg[:from])
	if n := len(before); n > 0 {
		switch before[n-1] {
		case "-g":
			return from, matching([]string{"1", "2", "4", "8"}, word)
		case "-c":
			return from, matching([]string{"8", "16", "32"}, word)
		case "-o":
			return from, nil
		}
	}
	if word == "" || word[0] == '-' {
		for _, o := range hexdump.Options {
			if strings.HasPrefix(o.Name, word) {
				items = append(items, o.Name)
			}
		}
		if e.view.doc.hex != nil && strings.HasPrefix("-r", word) {
			items = append(items, "-r")
		}
	}
	if word != "" && word[0] == '-' {
		return from, items
	}
	at, files := paths(word)
	if at > 0 {
		return from + at, files
	}
	return from, append(items, files...)
}

// aboutXxd says what an option of :xxd does, and what is set now.
func (e *Editor) aboutXxd(line, item string) string {
	if name, _, _ := strings.Cut(line, " "); name != "xxd" {
		return ""
	}
	if item == "-r" {
		return "go back to the text"
	}
	i := slices.IndexFunc(hexdump.Options, func(o struct{ Name, Doc string }) bool { return o.Name == item })
	if i < 0 {
		return ""
	}
	l := e.lastHexLayout(e.view.doc)
	onOff := map[bool]string{true: "on", false: "off"}
	now := map[string]string{
		"-g": fmt.Sprint(l.Group), "-c": fmt.Sprint(l.Row), "-e": onOff[l.Little], "-d": onOff[l.Decimal], "-o": fmt.Sprintf("%#x", l.Base),
	}[item]
	return hexdump.Options[i].Doc + " (now " + now + ")"
}

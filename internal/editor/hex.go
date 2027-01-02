package editor

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/hexdump"
	"github.com/jfetkotto/heka/internal/text"
)

var (
	// hexLimit is the largest file to show in hex, as a dump is over four times that.
	hexLimit = 16 << 20
	// hexTail is how many bytes are laid out anew after one that was added or removed. With
	// more than that, the rows after it stay as they are until the file is written, as undo
	// keeps a copy of all that has changed.
	hexTail = 1 << 20
)

// hexView is a document that shows the bytes of its file, and not the text. The text of the
// document is a dump of them for as long.
type hexView struct {
	layout hexdump.Layout
	// data is what the dump says, and starts the first byte of each row, and of the one that
	// would come next. Both are of base, which is the dump as it was last laid out.
	data      []byte
	starts    []int
	base      text.Rope
	since     edit.ChangeSet // from base to what the dump is now
	insertEnd int            // end of one continuous insertion, or -1 if edits diverged
	// bad is what is wrong with the dump now, which then cannot be laid out.
	bad   error
	stale bool // whether offsets are wrong, or rows not full, after a change in a large file
	// places is what characters has found out, by how many bytes a row has and the column.
	places map[[2]int][]int

	side textSide
}

// textSide is what a document has as a text, while it shows bytes.
type textSide struct {
	text     text.Rope
	history  edit.History
	eol      string
	mixed    bool
	indent   string
	indented bool
	switches []encodingSwitch
}

// encodingSwitch is a step in the history of a text with which its encoding changed, as the
// bytes were not of the old one any more. To undo it is to have the old one again, or the
// file would be written in another encoding than it was in.
type encodingSwitch struct {
	step     int
	from, to charset.Encoding
}

// travelled puts the encoding right after the history went to another step.
func (d *Document) travelled(was int) {
	if now := d.history.At(); d.hex == nil && now != was {
		d.encoding = switched(&d.history, d.switches, was, now, d.encoding)
	}
}

// switched returns the encoding at a step of a history, given the one at another step.
func switched(h *edit.History, switches []encodingSwitch, was, now int, enc charset.Encoding) charset.Encoding {
	for _, s := range slices.Backward(switches) {
		if h.Within(was, s.step) && !h.Within(now, s.step) {
			enc = s.from
		}
	}
	for _, s := range switches {
		if !h.Within(was, s.step) && h.Within(now, s.step) {
			enc = s.to
		}
	}
	return enc
}

// hexColumn is a part of the rows of a dump.
type hexColumn int

const (
	offsetColumn hexColumn = iota
	digitColumn
	textColumn
)

// hexPlace is a place in a dump that means the same in another one: a byte, and which
// character of it in a column.
type hexPlace struct {
	at     int
	column hexColumn
	sub    int
}

var errInHex = errors.New("not while the file is shown in hex: :xxd goes to the text")

// nulWithin is how far into a file a NUL byte says that it is not text.
const nulWithin = 8000

// notText reports whether something cannot be meant to be read, as it has a NUL byte.
func notText(t text.Rope) bool {
	return strings.IndexByte(t.Text(0, min(t.Len(), nulWithin)), 0) >= 0
}

// InHex reports whether the document shows the bytes of its file.
func (d *Document) InHex() bool { return d.hex != nil }

// fileText returns the text that the file would have if it was written now.
func (d *Document) fileText() text.Rope {
	if d.hex == nil {
		return d.text
	}
	s, _ := charset.Decode(string(d.hex.data))
	return text.New(s)
}

// setBase notes that a dump is laid out, with the bytes in it.
func (h *hexView) setBase(t text.Rope, data []byte) {
	h.data, h.starts = data, nil
	for at := 0; at < len(data); at += h.layout.Row {
		h.starts = append(h.starts, at)
	}
	h.starts = append(h.starts, len(data))
	h.rebase(t)
	h.stale = false
}

func (h *hexView) rebase(t text.Rope) { h.base, h.since, h.bad = t, unchanged(t.Len()), nil }

// change remembers whether new digits have only been appended to one
// insertion. Composition alone loses the order in which they were typed,
// and the cursor can move again before recovery takes a snapshot.
func (h *hexView) change(c edit.ChangeSet) {
	if h.since.Empty() {
		h.insertEnd = 0
	}
	for x, at := range c.Changes() {
		if x.From != x.To || at != x.From || h.insertEnd != 0 && h.insertEnd != x.From {
			h.insertEnd = -1
			break
		}
		h.insertEnd = at + len(x.Text)
	}
	h.since = h.since.Compose(c)
}

func (h *hexView) rows() int { return len(h.starts) - 1 }

// row returns where a row of base is: its start, how long its offset is, and how many bytes
// it has.
func (h *hexView) row(r int) (start, offset, n int) {
	start = h.base.LineStart(r)
	if r >= h.rows() {
		return start, 0, 0
	}
	head := h.base.Text(start, min(start+32, h.base.Len()))
	return start, strings.IndexByte(head, ':') + 2, h.starts[r+1] - h.starts[r]
}

// where returns what is at an offset of base. Between two bytes it is the second.
func (h *hexView) where(p int) hexPlace {
	r := min(h.base.Line(p), h.rows())
	start, offset, n := h.row(r)
	if r == h.rows() {
		return hexPlace{len(h.data), digitColumn, 0}
	}
	c := p - start - offset
	w := h.layout.HexWidth(n)
	switch {
	case c < 0:
		return hexPlace{h.starts[r], offsetColumn, c + offset}
	case c >= w+2:
		return hexPlace{h.starts[r] + c - w - 2, textColumn, 0}
	}
	best := -1
	for i := range n {
		if at := h.layout.HexAt(i); at+2 > c && (best < 0 || at < h.layout.HexAt(best)) {
			best = i
		}
	}
	if best < 0 {
		return hexPlace{h.starts[r+1], digitColumn, 0}
	}
	return hexPlace{h.starts[r] + best, digitColumn, max(c-h.layout.HexAt(best), 0)}
}

// place is the opposite of where. After the last byte it is where more would be added.
func (h *hexView) place(x hexPlace) int {
	if len(h.data) == 0 {
		return 0
	}
	i, last := x.at, false
	if i >= len(h.data) {
		i, last = len(h.data)-1, true
	}
	r := sort.SearchInts(h.starts, i+1) - 1
	start, offset, n := h.row(r)
	i -= h.starts[r]
	switch {
	case x.column == offsetColumn && last:
		return h.base.Len()
	case x.column == offsetColumn:
		return start + min(x.sub, offset)
	case x.column == textColumn && last:
		return start + offset + h.layout.TextAt(n, n)
	case x.column == textColumn:
		return start + offset + h.layout.TextAt(i, n)
	case last:
		return start + offset + h.layout.HexWidth(n)
	}
	return start + offset + h.layout.HexAt(i) + x.sub
}

// positions calls f for each range there is in a document, which can change it.
func (e *Editor) positions(d *Document, f func(edit.Range) edit.Range) {
	seen := false
	for _, v := range e.views {
		if v.doc == d {
			e.setSelection(v, v.sel.Transform(f))
			seen = true
		}
	}
	if !seen {
		d.sel = d.sel.Transform(f)
	}
	d.last = d.last.Transform(f)
	if e.prompt != nil {
		e.prompt.before.change(d, func(s edit.Selection) edit.Selection { return s.Transform(f) })
	}
	e.places(func(p *place) {
		if p.doc == d {
			p.at = f(p.at)
		}
	})
}

// moved keeps all places in a document while its text becomes another one. from says what is
// at an offset, or before it if it is the end of a range, and to where that is afterwards.
func (e *Editor) moved(d *Document, from func(p int, end bool) hexPlace, change func(), to func(x hexPlace, end bool) int) {
	type ends struct {
		a, b            hexPlace
		empty, backward bool
	}
	var all []ends
	e.positions(d, func(r edit.Range) edit.Range {
		// One character is only the cursor, and stays that.
		x := ends{a: from(r.From(), false), empty: r.Empty() || d.text.NextGrapheme(r.From()) == r.To(), backward: r.Backward()}
		if !x.empty {
			x.b = from(r.To(), true)
		}
		all = append(all, x)
		return r
	})
	change()
	i := 0
	e.positions(d, func(edit.Range) edit.Range {
		x := all[i]
		i++
		out := edit.Point(to(x.a, false))
		if !x.empty {
			out.Head = max(to(x.b, true), out.Anchor)
		}
		if x.backward {
			out = out.Flip()
		}
		return out
	})
}

// fromDump and toDump are for moved, with a dump that is laid out.
func (h *hexView) fromDump(p int, end bool) hexPlace {
	if end && p > 0 {
		p--
	}
	return h.where(p)
}

func (h *hexView) toDump(x hexPlace, end bool) int {
	p := h.place(x)
	if end && x.at < len(h.data) {
		p++
	}
	return p
}

// swapped has a document begin anew with another text, as nothing that was known of the old
// one is true of it.
func (e *Editor) swapped(d *Document, t text.Rope) {
	e.detach(d)
	e.edits++
	d.version++
	d.text = t
	d.folded, d.conflicts = folded{}, conflicts{}
	d.syntax = structure{asked: -1}
	d.git = gitState{branch: d.git.branch}
	e.hover, e.fill = nil, nil
	e.closeCompletion()
	e.linked.forget()
	d.top = 0
	for _, v := range e.views {
		if v.doc == d {
			v.top, v.skip, v.left = 0, 0, 0
		}
	}
}

// showHex shows the bytes of the file in place of its text.
func (e *Editor) showHex(d *Document, l hexdump.Layout) error {
	if h := d.hex; h != nil {
		return e.layAs(d, l)
	}
	switch {
	case d.fixed || d.commit != nil || d.output:
		return errors.New("this is no file, to show in hex")
	case e.comparing(d):
		return errCompared
	}
	return e.dumped(d, l)
}

var errCompared = errors.New("not while it is compared: close the other side first")

// dumped is showHex for any document that is a text, also one that git has.
func (e *Editor) dumped(d *Document, l hexdump.Layout) error {
	data, err := d.encoding.Encode(d.text.String())
	if err != nil {
		return err
	}
	if len(data) > hexLimit {
		return fmt.Errorf("the file is too large to show in hex (more than %d MB)", hexLimit>>20)
	}
	enc, was := d.encoding, d.text.String()
	h := &hexView{layout: l, side: textSide{d.text, d.history, d.eol, d.mixed, d.indent, d.indented, d.switches}}
	e.moved(d, func(p int, end bool) hexPlace {
		if end && p > 0 {
			p = d.text.PrevGrapheme(p)
		}
		return hexPlace{at: byteOf(was, enc, p), column: digitColumn}
	}, func() {
		dump := text.New(l.Dump(0, []byte(data)))
		h.setBase(dump, []byte(data))
		d.hex, d.history = h, edit.History{}
		e.swapped(d, dump)
		d.eol, d.mixed, d.indent, d.indented = "\n", false, "\t", true
	}, func(x hexPlace, end bool) int {
		if end {
			x.sub = 1
		}
		return h.toDump(x, end)
	})
	d.lastHex = &l
	return nil
}

// comparing reports whether a document is one side of a comparison.
func (e *Editor) comparing(d *Document) bool {
	return slices.ContainsFunc(e.views, func(v *View) bool { return v.doc == d && v.compared != nil })
}

// byteOf returns which byte of a file with a text is at an offset of the text.
func byteOf(s string, enc charset.Encoding, off int) int {
	switch enc {
	case charset.ASCII, charset.UTF8:
		return off
	}
	b, err := enc.Encode(s[:off])
	if err != nil {
		return off
	}
	return len(b)
}

// textOf is the opposite of byteOf.
func textOf(s string, enc charset.Encoding, at int) int {
	switch enc {
	case charset.ASCII, charset.UTF8:
		return min(at, len(s))
	}
	// Each character has its bytes, after a mark at the start.
	n := byteOf(s, enc, 0)
	for off, c := range s {
		size := 1
		switch enc {
		case charset.UTF8BOM:
			size = utf8.RuneLen(c)
		case charset.UTF16LE, charset.UTF16BE:
			size = 2 * text.UTF16Len(string(c))
		}
		if n += size; n > at {
			return off
		}
	}
	return len(s)
}

// synced returns the text side with what the bytes are now, which is one more step in its
// history if they are not as they were.
func (e *Editor) synced(d *Document) (textSide, charset.Encoding) {
	h := d.hex
	side := h.side
	side.history = side.history.Snapshot()
	if was, err := d.encoding.Encode(side.text.String()); err == nil && was == string(h.data) {
		return side, d.encoding
	}
	s, enc := charset.Decode(string(h.data))
	now := text.New(s)
	c := changeTo(side.text, now)
	side.history.Checkpoint()
	var at edit.Selection // where the change is, for undo to go there
	for x := range c.Changes() {
		at = edit.Select(0, edit.Point(x.From))
		break
	}
	side.history.Record(e.now(), side.text, c, at, at)
	side.history.Checkpoint()
	side.text = now
	if enc != d.encoding {
		side.switches = append(slices.Clip(side.switches), encodingSwitch{side.history.At(), d.encoding, enc})
	}
	return side, enc
}

// showText goes back from the bytes to the text.
func (e *Editor) showText(d *Document) error {
	if err := e.hexDone(d); err != nil {
		return err
	}
	if e.comparing(d) {
		return errCompared
	}
	h := d.hex
	side, enc := e.synced(d)
	s := side.text.String()
	e.moved(d, h.fromDump, func() {
		d.hex, d.history, d.encoding, d.switches = nil, side.history, enc, side.switches
		e.swapped(d, side.text)
		d.eol, d.mixed, d.indent, d.indented = side.eol, side.mixed, side.indent, side.indented
		d.detectLineEnding()
	}, func(x hexPlace, end bool) int {
		at := textOf(s, enc, x.at)
		if end || at > 0 && at < len(s) {
			at = d.text.PrevGrapheme(d.text.NextGrapheme(at)) // the byte can be inside of one
		}
		if end {
			at = d.text.NextGrapheme(at)
		}
		return at
	})
	d.detectLanguage()
	e.parse(d)
	e.attach(d)
	return nil
}

// layAs changes the layout of a dump. Its history begins anew, as that is of the old one:
// what was done until then becomes one step of the text's.
func (e *Editor) layAs(d *Document, l hexdump.Layout) error {
	if err := e.hexDone(d); err != nil {
		return err
	}
	h := d.hex
	if h.layout == l {
		return nil
	}
	h.side, d.encoding = e.synced(d)
	e.moved(d, h.fromDump, func() {
		h.layout = l
		dump := text.New(l.Dump(0, h.data))
		h.setBase(dump, h.data)
		d.history = edit.History{}
		e.swapped(d, dump)
	}, h.toDump)
	d.lastHex = &l
	return nil
}

// hexDone has a dump laid out in full, or says what is wrong with it.
func (e *Editor) hexDone(d *Document) error {
	h := d.hex
	e.layOut(d)
	if h.bad != nil {
		return h.bad
	}
	if h.stale {
		e.hexChange(d, []edit.Change{{To: d.text.Len(), Text: h.layout.Dump(0, h.data)}}, h.fromDump, func(t text.Rope) { h.setBase(t, h.data) })
	}
	return nil
}

// hexChange makes a change to a dump that is part of the last step in its history.
func (e *Editor) hexChange(d *Document, changes []edit.Change, from func(int, bool) hexPlace, done func(text.Rope)) {
	h := d.hex
	e.moved(d, from, func() {
		c, err := edit.NewChangeSet(d.text.Len(), changes...)
		if err != nil {
			panic(err) // they are of rows, in order
		}
		if !c.Empty() {
			sel := d.sel
			if v := e.viewOf(d); v != nil {
				sel = v.sel
			}
			d.history.Record(e.now(), d.text, c, sel, sel.Map(c))
			e.changeDoc(d, c)
		}
		done(d.text)
	}, h.toDump)
	// The step ends where the cursor is now.
	if v := e.viewOf(d); v != nil {
		d.history.Record(e.now(), d.text, unchanged(d.text.Len()), v.sel, v.sel)
	}
}

// hexCell is a byte as it is after a change, with where its digits and its character are in
// the dump that is not laid out yet, or -1.
type hexCell struct {
	val  byte
	from int // the byte that it was, or -1
	hex  [2]int
	text int
}

type hexDigit struct {
	c     rune
	from  int // the byte that it was in, or -1
	group int
	pos   int
	first bool // whether there is something between it and the one before
}

// hexAdded are bytes that were put in before another one, and not as digits among others.
type hexAdded struct {
	before int
	data   []byte
	pos    int
	dump   bool
}

// hexRegion is some rows that were changed.
type hexRegion struct {
	first, last int // of base
	from, to    int // in the dump as it is now
	cells       []hexCell
	counts      []int // how many bytes each row has, if they are to stay in those
	// digits and text are what find has found out about the cells.
	digits, text []shownCell
}

// regions returns the rows that have changed.
func (h *hexView) regions() []*hexRegion {
	var out []*hexRegion
	next := 0 // where the row after the last of them begins
	for c := range h.since.Changes() {
		if c.To < next {
			continue // there can be one for each byte
		}
		first, last := h.base.Line(c.From), h.base.Line(c.To)
		next = h.base.LineStart(min(last+1, h.base.Lines()-1))
		if first == h.rows() {
			first = max(first-1, 0) // the last row can have room for what comes after it
		}
		if n := len(out); n > 0 && first <= out[n-1].last+1 {
			out[n-1].last = max(out[n-1].last, last)
			continue
		}
		out = append(out, &hexRegion{first: first, last: last})
	}
	for _, r := range out {
		r.from = h.since.MapPos(h.base.LineStart(r.first), edit.Before)
		r.to = h.since.NewLen()
		if r.last+1 < h.base.Lines() {
			r.to = h.since.MapPos(h.base.LineStart(r.last+1), edit.Before)
		}
	}
	return out
}

// bytes returns which bytes the rows of a region had.
func (h *hexView) bytes(r *hexRegion) (from, to int) {
	return h.starts[min(r.first, h.rows())], h.starts[min(r.last+1, h.rows())]
}

// isDump reports whether a text is rows of a dump, by the offset that each has.
func isDump(l hexdump.Layout, s string) bool {
	if !endsLine(s) {
		return false
	}
	for line := range strings.Lines(s) {
		if offset, _, _ := l.Split(strings.TrimRight(line, "\r\n")); offset == "" {
			return false
		}
	}
	return true
}

// read finds out what the changed rows say. Where the columns were tells what a change was
// made to: what is typed among the digits is digits, and in the text it is that. A byte of
// which either is gone is gone. offsets is set if something was typed in those.
func (h *hexView) read(r *hexRegion, now text.Rope, allowPartial bool) (offsets bool, err error) {
	l := h.layout
	b0, b1 := h.bytes(r)
	var digits []hexDigit
	var added []hexAdded
	chars := make([]int, b1-b0) // where the character of each byte is now
	for i := range chars {
		chars[i] = -1
	}
	gap := true
	add := func(c rune, from, group, pos int) {
		digits = append(digits, hexDigit{c, from, group, pos, gap})
		gap = false
	}
	// Between the changes there can be very many parts that stay, so each only has what is in it gone
	// through, and not its row.
	row, start, offset, n, next := 0, 0, 0, 0, 0
	keep := func(a, b, by int) {
		for at := a; at < b; at = next {
			if at >= next {
				row = h.base.Line(at)
				start, offset, n = h.row(row)
				next = h.base.Len() + 1
				if row+1 < h.base.Lines() {
					next = h.base.LineStart(row + 1)
				}
			}
			if row > r.last || row >= h.rows() {
				return
			}
			gap = gap || a <= start
			first, digit := h.starts[row], start+offset
			for i := max(a-digit-l.TextAt(0, n), 0); i < n && digit+l.TextAt(i, n) < b; i++ {
				chars[first+i-b0] = digit + l.TextAt(i, n) + by
			}
			for g := max(a-digit, 0) / (2*l.Group + 1) * l.Group; g < n && digit+l.HexAt(g)-2*l.Group < b; g += l.Group {
				size := min(l.Group, n-g)
				for k := range size {
					i := g + k
					if l.Little {
						i = g + size - 1 - k
					}
					p := digit + l.HexAt(i)
					if k == 0 && a <= p-1 && p-1 < b {
						gap = true
					}
					for nibble := range 2 {
						if q := p + nibble; a <= q && q < b {
							add(rune(h.base.Byte(q)), first+i, first+g, q+by)
						}
					}
				}
			}
		}
	}
	insert := func(p int, s string, pos int) error {
		row := h.base.Line(p)
		start, offset, n := h.row(row)
		c, w := p-start-offset, l.HexWidth(n)
		before := h.starts[min(row, h.rows())]
		switch {
		case isDump(l, s) && (c < 0 || row >= h.rows()):
			data, err := l.Parse(s)
			if err != nil {
				return err
			}
			added = append(added, hexAdded{before, data, pos, true})
		case c < 0:
			offsets = true
		case row < h.rows() && c >= w+2:
			added = append(added, hexAdded{before + c - w - 2, []byte(s), pos, false})
		case strings.Contains(s, "\n"):
			gap = true
			for line := range strings.Lines(s) {
				head, hex, _ := l.Split(strings.TrimRight(line, "\r\n"))
				for i, c := range hex {
					if c == ' ' || c == '\t' {
						gap = true
						continue
					}
					add(c, -1, -1, pos+len(head)+i)
				}
				gap = true
				pos += len(line)
			}
		default:
			for i, c := range s {
				if c == ' ' || c == '\t' {
					gap = true
					continue
				}
				add(c, -1, -1, pos+i)
			}
		}
		return nil
	}

	at, by := h.base.LineStart(r.first), r.from-h.base.LineStart(r.first)
	end := h.base.Len()
	if r.last+1 < h.base.Lines() {
		end = h.base.LineStart(r.last + 1)
	}
	for c, to := range h.since.Changes() {
		if c.To < at || c.From < h.base.LineStart(r.first) {
			continue
		}
		if c.From > end || c.From == end && r.last+1 < h.base.Lines() {
			break
		}
		if at < c.From {
			keep(at, c.From, by)
		}
		if c.Text != "" {
			if err := insert(c.From, c.Text, to); err != nil {
				return offsets, err
			}
		}
		at, by = c.To, to+len(c.Text)-c.To
	}
	if at < end {
		keep(at, end, by)
	}

	var cells []hexCell
	for len(digits) > 0 {
		n := 1
		for n < len(digits) && !digits[n].first {
			// Little-endian groups stay apart, as together they would be another number.
			if a, b := digits[n-1], digits[n]; l.Little && a.group >= 0 && b.group >= 0 && a.group != b.group {
				break
			}
			n++
		}
		word := digits[:n]
		digits = digits[n:]
		line := now.Line(word[0].pos) + 1
		for _, x := range word {
			if !hexdump.IsDigit(x.c) {
				return offsets, fmt.Errorf("line %d: %c is not a hex digit", line, x.c)
			}
		}
		// During recovery keep the complete bytes of an insertion. Only
		// drop an unmatched new digit between intact bytes of the base.
		if allowPartial && n%2 != 0 {
			first := slices.IndexFunc(word, func(x hexDigit) bool { return x.from < 0 })
			if first >= 0 && first%2 == 0 {
				end := first
				for end < n && word[end].from < 0 {
					end++
				}
				if end%2 != 0 && word[end-1].pos+1 == h.insertEnd {
					word = slices.Delete(word[:n:n], end-1, end)
					n--
				}
			}
		}
		if n%2 != 0 {
			var sb strings.Builder
			for _, x := range word {
				sb.WriteRune(x.c)
			}
			return offsets, fmt.Errorf("line %d: %s has half a byte", line, sb.String())
		}
		from := len(cells)
		for i := 0; i < n; i += 2 {
			b, _ := l.Digits(string([]rune{word[i].c, word[i+1].c}))
			cells = append(cells, hexCell{b[0], max(word[i].from, word[i+1].from), [2]int{word[i].pos, word[i+1].pos}, -1})
		}
		if l.Little {
			slices.Reverse(cells[from:])
		}
	}

	flush := func(before int) {
		for len(added) > 0 && added[0].before <= before {
			x := added[0]
			added = added[1:]
			for i, b := range x.data {
				c := hexCell{b, -1, [2]int{-1, -1}, x.pos + i}
				if x.dump { // it has more characters than bytes, and any of them does
					c.hex, c.text = [2]int{x.pos + i, x.pos + i}, -1
				}
				r.cells = append(r.cells, c)
			}
		}
	}
	r.cells = nil
	for _, c := range cells {
		if c.from >= 0 {
			flush(c.from)
			if c.text = chars[c.from-b0]; c.text < 0 {
				continue
			}
		}
		r.cells = append(r.cells, c)
	}
	flush(len(h.data))
	return offsets, nil
}

// find returns the place of a cell by an offset in the dump that is not laid out, or of the
// one before it if it is the end of a range. first is the number of the first cell.
func (r *hexRegion) find(p, first int, column hexColumn, end bool) hexPlace {
	is := &r.digits
	if column == textColumn {
		is = &r.text
	}
	if *is == nil {
		*is = r.shown(column)
	}
	from := func(p int) int { return sort.Search(len(*is), func(i int) bool { return (*is)[i].at >= p }) }
	i := from(p)
	if end && i > 0 {
		i = from((*is)[i-1].at) // several bytes can be at one place, and it is the first of them
	}
	if i == len(*is) {
		return hexPlace{first + len(r.cells), column, 0}
	}
	return hexPlace{first + (*is)[i].cell, column, (*is)[i].sub}
}

// shownCell is where a digit or the character of a byte is, and which digit.
type shownCell struct{ at, cell, sub int }

// shown returns those of a column in the order that they are in.
func (r *hexRegion) shown(column hexColumn) []shownCell {
	out := make([]shownCell, 0, 2*len(r.cells))
	for i, c := range r.cells {
		of := c.hex[:]
		if column == textColumn {
			of = []int{c.text}
		}
		for sub, at := range of {
			if at >= 0 {
				out = append(out, shownCell{at, i, sub})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b shownCell) int { return cmp.Compare(a.at, b.at) })
	return out
}

// layOut puts the dump right after a change to it: the bytes that were changed in one column
// change in the other, and rows have as many as they should. If it does not say what the
// bytes are, it stays as it is.
func (e *Editor) layOut(d *Document) {
	h := d.hex
	if h.since.Empty() {
		return
	}
	regions := h.regions()
	offsets := false
	for _, r := range regions {
		o, err := h.read(r, d.text, false)
		if err != nil {
			if h.bad == nil || h.bad.Error() != err.Error() {
				e.fail(err)
			}
			h.bad = err
			return
		}
		offsets = offsets || o
	}
	if offsets {
		e.fail(errors.New("offsets cannot be changed"))
	}

	// What has as many bytes as before stays in its rows. From the first that has not, all
	// moves, or only what was changed if that is too much.
	grown := slices.IndexFunc(regions, func(r *hexRegion) bool { a, b := h.bytes(r); return len(r.cells) != b-a })
	_, lastByte := h.bytes(regions[len(regions)-1])
	all := grown >= 0 && len(h.data)-lastByte <= hexTail
	for i, r := range regions {
		if grown < 0 || i < grown {
			for row := r.first; row <= r.last && row < h.rows(); row++ {
				r.counts = append(r.counts, h.starts[row+1]-h.starts[row])
			}
			continue
		}
		n := len(r.cells)
		for ; n > 0; n -= min(n, h.layout.Row) {
			r.counts = append(r.counts, min(n, h.layout.Row))
		}
		if k := len(r.counts); k > 1 && r.counts[k-1] < h.layout.Row/2 && !all {
			r.counts[k-2] += r.counts[k-1]
			r.counts = r.counts[:k-1]
		}
	}
	data, starts, firsts := h.rebuilt(regions)

	oldPos := h.since.OldPositions() // there can be very many cursors
	from := func(p int, end bool) hexPlace {
		q := p
		if end {
			q = max(p-1, 0)
		}
		i := sort.Search(len(regions), func(i int) bool { return q < regions[i].to || regions[i].to == d.text.Len() })
		x := h.where(oldPos(q))
		if i == len(regions) || q < regions[i].from {
			if i > 0 { // it has moved by what was added and removed before it
				_, b := h.bytes(regions[i-1])
				x.at += firsts[i-1] + len(regions[i-1].cells) - b
			}
			return x
		}
		if x.column != offsetColumn {
			return regions[i].find(p, firsts[i], x.column, end)
		}
		at := regions[i].find(p, firsts[i], digitColumn, end)
		if sub := q - d.text.LineStart(d.text.Line(q)); sub < 8 && !end {
			return hexPlace{at.at, offsetColumn, sub}
		}
		return at
	}

	var changes []edit.Change
	if all {
		var out []byte
		r := regions[grown]
		for i := 0; i < grown; i++ {
			changes = append(changes, h.rowChanges(regions[i], data, firsts[i], d.text)...)
		}
		for at := firsts[grown]; at < len(data); at += h.layout.Row {
			out = append(h.layout.AppendRow(out, at, data[at:min(at+h.layout.Row, len(data))]), '\n')
		}
		changes = append(changes, edit.Change{From: r.from, To: d.text.Len(), Text: string(out)})
		row := min(r.first, h.rows())
		starts = starts[:row]
		for at := firsts[grown]; at < len(data); at += h.layout.Row {
			starts = append(starts, at)
		}
		starts = append(starts, len(data))
	} else {
		for i, r := range regions {
			changes = append(changes, h.rowChanges(r, data, firsts[i], d.text)...)
		}
	}
	stale := h.stale || grown >= 0 && !all
	e.hexChange(d, changes, from, func(t text.Rope) {
		h.data, h.starts, h.stale = data, starts, stale
		h.rebase(t)
	})
	if grown >= 0 && !all && !offsets {
		e.say("the offsets after this are put right when the file is written")
	}
}

// rebuilt returns the bytes and the starts of the rows with those of some regions replaced,
// and the first byte of each region.
func (h *hexView) rebuilt(regions []*hexRegion) (data []byte, starts, firsts []int) {
	data = make([]byte, 0, len(h.data)+64)
	starts = make([]int, 0, len(h.starts)+4)
	at, row := 0, 0
	keep := func(to int) {
		by := len(data) - at
		for ; row < to; row++ {
			starts = append(starts, h.starts[row]+by)
		}
		data = append(data, h.data[at:h.starts[to]]...)
		at = h.starts[to]
	}
	for _, r := range regions {
		keep(min(r.first, h.rows()))
		firsts = append(firsts, len(data))
		n := len(data)
		for _, c := range r.counts {
			starts = append(starts, n)
			n += c
		}
		for _, c := range r.cells {
			data = append(data, c.val)
		}
		row = min(r.last+1, h.rows())
		at = h.starts[row]
	}
	keep(h.rows())
	return data, append(starts, len(data)), firsts
}

// rowChanges returns what makes the rows of a region as they should be.
func (h *hexView) rowChanges(r *hexRegion, data []byte, at int, now text.Rope) []edit.Change {
	var rows []string
	for _, n := range r.counts {
		rows = append(rows, string(h.layout.AppendRow(nil, at, data[at:at+n]))+"\n")
		at += n
	}
	old := slices.Collect(strings.Lines(now.Text(r.from, r.to)))
	if len(old) != len(rows) {
		return []edit.Change{{From: r.from, To: r.to, Text: strings.Join(rows, "")}}
	}
	var out []edit.Change
	p := r.from
	for i, s := range old {
		if s != rows[i] {
			out = append(out, edit.Change{From: p, To: p + len(s), Text: rows[i]})
		}
		p += len(s)
	}
	return out
}

// reread takes in a change that the history made, after which the dump is one that was laid
// out before. It returns false if it is not, as when half a byte was typed.
func (h *hexView) reread(now text.Rope) bool {
	if h.since.Empty() {
		return true
	}
	regions := h.regions()
	for _, r := range regions {
		for line := range strings.Lines(now.Text(r.from, r.to)) {
			row, ok := strings.CutSuffix(line, "\n")
			offset, hex, _ := h.layout.Split(row)
			b, err := h.layout.Digits(hex)
			if !ok || err != nil || len(b) == 0 || !h.layout.IsOffset(offset) || !bytes.HasSuffix(h.layout.AppendRow(nil, 0, b), []byte(row[len(offset):])) || len(row)-len(offset) != h.layout.TextAt(len(b), len(b)) {
				return false
			}
			r.counts = append(r.counts, len(b))
			for _, c := range b {
				r.cells = append(r.cells, hexCell{val: c})
			}
		}
	}
	was, wrong := h.rows(), h.stale
	h.data, h.starts, _ = h.rebuilt(regions)
	h.rebase(now)
	rows := h.rows()
	h.stale = false
	for i := 0; i+1 < rows && !h.stale; i++ {
		h.stale = h.starts[i+1]-h.starts[i] != h.layout.Row
	}
	if wrong { // any of them can still be, or be right again
		h.stale = h.stale || !h.numbered(0, rows)
		return true
	}
	more := 0 // rows than there were
	for _, r := range regions {
		// The rows after it have all moved as far as the next one.
		first := min(r.first, was) + more
		h.stale = h.stale || !h.numbered(first, min(first+len(r.counts)+1, rows))
		more += len(r.counts) - (min(r.last+1, was) - min(r.first, was))
	}
	return true
}

// numbered reports whether some rows begin with the right offsets.
func (h *hexView) numbered(from, to int) bool {
	for line := range strings.Lines(h.base.Text(h.base.LineStart(from), h.base.LineStart(to))) {
		if !strings.HasPrefix(line, h.layout.Offset(h.starts[from])) {
			return false
		}
		from++
	}
	return true
}

// lastHexLayout returns the layout that a file is to have in hex: the one that it had, or
// that of the settings.
func (e *Editor) lastHexLayout(d *Document) hexdump.Layout {
	if d.lastHex != nil {
		return *d.lastHex
	}
	if l := e.options.Hex; l.Check() == nil {
		return l
	}
	return hexdump.Default
}

// otherColumn goes to the same byte in the other column of a dump.
func (e *Editor) otherColumn() {
	v := e.view
	h := v.doc.hex
	if h == nil {
		e.fail(errors.New("only for a file in hex: :xxd shows it so"))
		return
	}
	if !h.since.Empty() {
		return // it says already what is wrong
	}
	to := digitColumn
	if h.where(v.sel.Primary().Cursor(v.doc.text)).column == digitColumn {
		to = textColumn
	}
	e.transform(func(t text.Rope, r edit.Range) edit.Range {
		x := h.where(r.Cursor(t))
		return edit.Point(h.place(hexPlace{x.at, to, 0}))
	})
	e.mode = Normal
}

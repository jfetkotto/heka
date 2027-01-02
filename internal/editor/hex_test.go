package editor

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/hexdump"
	"github.com/jfetkotto/heka/internal/text"
)

// inHex opens a file with this in it in hex.
func inHex(t *testing.T, data, options string) *Editor {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.WriteFile("a", []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	e := openTest(t)
	if err := e.ShowHex(append(strings.Fields(options), "a")); err != nil {
		t.Fatal(err)
	}
	e.settle()
	checkHex(t, e)
	return e
}

// checkHex checks that a dump is laid out, unless heka says what is wrong with it.
func checkHex(t *testing.T, e *Editor) {
	t.Helper()
	h := e.view.doc.hex
	if h == nil || h.bad != nil {
		return
	}
	got := e.view.doc.text.String()
	if want := h.layout.Dump(0, h.data); got != want && !h.stale {
		t.Fatalf("the dump of %q is\n%swant\n%s", h.data, got, want)
	}
	if data, err := h.layout.Parse(got); err != nil || !bytes.Equal(data, h.data) {
		t.Fatalf("the dump of %q says %q, %v", h.data, data, err)
	}
	if h.base.String() != got || h.starts[len(h.starts)-1] != len(h.data) {
		t.Fatalf("the base is behind")
	}
}

func hexBytes(e *Editor) string { return string(e.view.doc.hex.data) }

func TestHexEdits(t *testing.T) {
	const abc = "abcdefghijklmnopqrstuvwxyz"
	for _, c := range []struct{ data, options, keys, want string }{
		// Digits, from the first one on.
		{"abc", "", "r7", "qbc"},
		{"abc", "", "r0", "\x01bc"},
		{"abc", "", "i00<esc>", "\x00abc"},
		{"abcd", "", "llllli00 01 <esc>", "ab\x00\x01cd"},
		{"abcd", "", "vld", "bcd"},
		{"abcd", "", "vlllcff<esc>", "\xffcd"},
		{abc, "", "xd", "qrstuvwxyz"},
		{abc, "", "xc00<esc>", "\x00qrstuvwxyz"},
		{abc, "", "xyp", "abcdefghijklmnop" + abc},
		{abc, "", "xygep", abc + "abcdefghijklmnop"},
		{abc, "", "wO00<esc>", "\x00" + abc},
		{abc, "", "wo00<esc>", "abcdefghijklmnop\x00qrstuvwxyz"},
		{abc, "", "geA!<esc>", abc + "!"},
		{abc, "", "I00<esc>", "\x00" + abc},
		{abc, "", "%d", ""},
		{abc, "", "ri", abc},
		{"", "", "i7f45<esc>", "\x7fE"},
		// The text.
		{"a\x00\xffd", "", "gxr!", "!\x00\xffd"},
		{"a\x00\xffd", "", "gxi!<esc>", "!a\x00\xffd"},
		{"a\x00\xffd", "", "gxié<esc>", "éa\x00\xffd"},
		{"a\x00\xffd", "", "gxi<ret><esc>", "\na\x00\xffd"},
		{"{}", "", "gxa<ret><esc>", "{\n}"},
		{"a\x00\xffd", "", "gxvllyP", "a\x00\xffa\x00\xffd"},
		{"a\x00\xffd", "", "gxvll~", "A\x00\xffd"},
		{"a\x00\xffd", "", "gxlr.", "a.\xffd"},
		{"a\x00\xffd", "", "gxld", "a\xffd"},
		{"ab\ncd", "", "gxvllyP", "ab\nab\ncd"},
		{abc, "", "gxllllvjd", "abcdvwxyz"},
		// Little-endian groups.
		{"abcdefgh", "-e", "r0", "\x01bcdefgh"},
		{"abcdefgh", "-e", "gxi!<esc>", "!abcdefgh"},
		{"abcdefgh", "-e", "llllllllxu", "abcdefgh"},
		{"abcde", "-e", "geA!<esc>", "abcde!"},
	} {
		e := inHex(t, c.data, c.options)
		feed(t, e, c.keys)
		checkHex(t, e)
		if got := hexBytes(e); got != c.want {
			t.Errorf("%q in %q makes %q, want %q\n%s", c.keys, c.data, got, c.want, e.view.doc.text)
			continue
		}
		feed(t, e, ":w<ret>")
		if got := onDisk(t, "a"); got != c.want {
			t.Errorf("%q in %q wrote %q", c.keys, c.data, got)
		}
		if e.view.doc.Modified() {
			t.Errorf("%q: modified after :w", c.keys)
		}
	}
}

func TestHexBad(t *testing.T) {
	e := inHex(t, "abcd", "")
	want := func(msg string) {
		t.Helper()
		if got, _ := e.Status(); got != msg {
			t.Errorf("it says %q, want %q", got, msg)
		}
	}
	feed(t, e, "i0<esc>")
	want("line 1: 06162 has half a byte")
	feed(t, e, ":w<ret>")
	want("line 1: 06162 has half a byte")
	feed(t, e, ":xxd<ret>")
	want("line 1: 06162 has half a byte")
	if got := onDisk(t, "a"); got != "abcd" {
		t.Errorf("it wrote %q", got)
	}
	feed(t, e, "i1<esc>")
	checkHex(t, e)
	if h := e.view.doc.hex; h.bad != nil || len(h.data) != 5 {
		t.Errorf("%q, %v", h.data, h.bad)
	}
	feed(t, e, "u")
	checkHex(t, e)
	if hexBytes(e) != "abcd" {
		t.Errorf("undo gives %q", hexBytes(e))
	}
	feed(t, e, "ggllllllllllrg")
	want("g is not a hex digit: g x goes to the text")
	feed(t, e, "J")
	want(errInHex.Error())
	feed(t, e, "gghi00<esc>")
	want("offsets cannot be changed")
	if hexBytes(e) != "abcd" {
		t.Errorf("typing in an offset gives %q", hexBytes(e))
	}
}

// What comes among the digits that is none of them shows, such as a space that is no gap in a
// dump. A tab is one, as other programs print bytes with tabs between them.
func TestHexSpaces(t *testing.T) {
	for _, c := range []struct{ keys, paste, wrong, says string }{
		{"i<tab>", "", "", ""},
		{"lllli<tab>", "", "", ""},
		{"i<tab><tab>", "", "", ""},
		{"i<tab><space>", "", "", ""},
		{"i41<tab>", "", "", ""},
		{"i", "48\t\t89\t", "", ""},
		{"i", "48 \t 89", "", ""},
		{"i4<tab>", "", "4", "line 1: 4 has half a byte"},
		{"i", "\u00a0", "\u00a0", "line 1: \u00a0 is not a hex digit"},
		{"i", "48\u00a089\u00a0e5", "\u00a0|\u00a0", "line 1: \u00a0 is not a hex digit"},
		{"i", "48\u200389", "\u2003", "line 1: \u2003 is not a hex digit"},
		{"", "if x {\n\t\tf()\n}\n", "6if|x|{|f()|}|2", "line 1: 6 has half a byte"},
	} {
		e := inHex(t, "abcdefgh", "")
		feed(t, e, c.keys)
		if c.paste != "" {
			e.HandlePaste(c.paste)
		}
		d, wrong := e.view.doc, []string(nil)
		shown := d.text.String()
		for _, s := range d.Highlights(0, d.text.Len()) {
			if s.Scope == "error" {
				wrong = append(wrong, d.text.Text(s.From, s.To))
			}
		}
		if got := strings.Join(wrong, "|"); got != c.wrong {
			t.Errorf("%q with %q has %q for wrong, want %q in\n%s", c.keys, c.paste, got, c.wrong, shown)
		}
		if c.keys != "" {
			feed(t, e, "<esc>")
		}
		checkHex(t, e)
		if got, _ := e.Status(); got != c.says {
			t.Errorf("%q with %q says %q, want %q", c.keys, c.paste, got, c.says)
		}
	}
}

// Whatever is done, the dump says what the bytes are, and undo goes back through all of it.
func TestHexAtRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	keys := []string{"w", "b", "j", "k", "l", "h", "gx", "ge", "gg", "x", "v", "<esc>", "d", "y", "p", "P", "r0", "rf",
		"i00<esc>", "i1<esc>", "a0a 0b<esc>", "i<backspace><esc>", "i<del><esc>", "o41<esc>", "O42<esc>", "cff<esc>", "u", "U", "u", "C", ",", "~", "i<ret><esc>", "R", "A!<esc>",
		"<A-u>", "i<C-k><esc>", "i<C-u><esc>"}
	defer func(n int) { hexTail = n }(hexTail)
	for round := range 600 {
		hexTail = []int{1 << 20, 16}[round%2] // the latter as if the file were a large one
		l := hexdump.Layout{Group: 1 << r.IntN(4), Row: 1 + r.IntN(20), Little: r.IntN(2) == 0}
		data := make([]byte, r.IntN(60))
		for i := range data {
			data[i] = "az\x00\xff\n. :0"[r.IntN(9)]
		}
		options := fmt.Sprintf("-g%d -c%d", l.Group, l.Row)
		if l.Little {
			options = "-e " + options
		}
		e := inHex(t, string(data), options)
		done := ""
		for range 25 {
			k := keys[r.IntN(len(keys))]
			done += k
			func() {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("round %d: %s on %q after %q: %v", round, options, data, done, p)
					}
				}()
				feed(t, e, k)
			}()
			if h := e.view.doc.hex; h.bad == nil && !h.stale && h.layout.Dump(0, h.data) != e.view.doc.text.String() {
				t.Errorf("round %d: %s on %q after %q", round, options, data, done)
			}
			checkHex(t, e)
		}
		feed(t, e, "<esc>")
		for e.view.doc.history.At() > 0 {
			feed(t, e, "u")
			checkHex(t, e)
		}
		if got := hexBytes(e); got != string(data) {
			t.Fatalf("round %d: %s: undo of %q gives %q, want %q", round, options, done, got, data)
		}
	}
}

// To change each byte there is does not look for the place of each from the start of its row.
func TestHexAll(t *testing.T) {
	e := inHex(t, strings.Repeat("0123456789abcde\x00", 1<<13), "")
	change := func(key, want string) {
		t.Helper()
		began := time.Now()
		feed(t, e, key)
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("%s in 128 KB took %v", key, took)
		}
		if got := hexBytes(e); got != strings.Repeat(want, 1<<17) {
			t.Errorf("after %s it is %q...", key, got[:min(len(got), 40)])
		}
	}
	feed(t, e, "%")
	change("r0", "\x00")
	h := e.view.doc.hex
	var texts []edit.Range
	for row := range h.rows() {
		end := h.base.LineEnd(row)
		texts = append(texts, edit.Range{Anchor: end - 16, Head: end})
	}
	e.setSelection(e.view, edit.Select(0, texts...))
	change("rz", "z")
}

func TestHexAndText(t *testing.T) {
	project(t, "a=one\ntwo\n")
	e := openTest(t, "a")
	d := e.view.doc
	feed(t, e, "jl")
	at := e.view.sel.Primary().Cursor(d.text)
	feed(t, e, "Ma:xxd<ret>")
	if d.hex == nil {
		t.Fatal(e.Status())
	}
	checkHex(t, e)
	if x := d.hex.where(e.view.sel.Primary().Cursor(d.text)); x.at != at || x.sub != 0 {
		t.Errorf("the cursor is at %+v, want byte %d", x, at)
	}
	feed(t, e, "r6gxrW:xxd<ret>")
	if got := d.text.String(); got != "one\ntWo\n" || d.hex != nil || !d.Modified() {
		t.Errorf("back in the text there is %q", got)
	}
	if got := e.view.sel.Primary().Cursor(d.text); got != at {
		t.Errorf("the cursor is at %d, want %d", got, at)
	}
	feed(t, e, "gg'a")
	feed(t, e, "u")
	if got := d.text.String(); got != "one\ntwo\n" || d.Modified() {
		t.Errorf("undo gives %q", got)
	}
	// What was not written before is still that.
	feed(t, e, "ggi!<esc>:xxd<ret>")
	if !d.Modified() {
		t.Error("changes of the text are forgotten in hex")
	}
	feed(t, e, ":w<ret>")
	if got := onDisk(t, "a"); got != "!one\ntwo\n" || d.Modified() {
		t.Errorf("it wrote %q", got)
	}
	feed(t, e, ":xxd -r<ret>uu")
	if got := d.text.String(); got != "one\ntwo\n" || !d.Modified() {
		t.Errorf("undo gives %q", got)
	}
}

func TestHexLayouts(t *testing.T) {
	e := inHex(t, "abcdefgh\x00ijklmnopq", "")
	d := e.view.doc
	want := func(layout, msg string) {
		t.Helper()
		checkHex(t, e)
		if got := d.hex.layout.String(); got != layout {
			t.Errorf("the layout is %s, want %s", got, layout)
		}
		if got, _ := e.Status(); got != msg {
			t.Errorf("it says %q", got)
		}
	}
	feed(t, e, "wlr0:xxd -c 8<ret>")
	want("8 bytes in twos", "xxd: 8 bytes in twos")
	feed(t, e, ":xxd -g4<ret>")
	want("8 bytes in fours", "xxd: 8 bytes in fours")
	feed(t, e, ":xxd -e -g 8<ret>")
	want("8 bytes in eights, little-endian", "xxd: 8 bytes in eights, little-endian")
	feed(t, e, ":xxd -g 3<ret>")
	want("8 bytes in eights, little-endian", "a group has 1, 2, 4 or 8 bytes, and not 3")
	feed(t, e, ":xxd -e<ret>")
	want("8 bytes in twos", "xxd: 8 bytes in twos")
	if !d.Modified() || hexBytes(e) != "ab\x03defgh\x00ijklmnopq" {
		t.Errorf("a new layout has %q", hexBytes(e))
	}
	feed(t, e, ":xxd<ret>:xxd<ret>")
	want("8 bytes in twos", "xxd: 8 bytes in twos")
	feed(t, e, ":xxd<ret>u")
	if got := d.text.String(); got != "abcdefgh\x00ijklmnopq" {
		t.Errorf("undo in the text gives %q", got)
	}
}

func TestOpenNotText(t *testing.T) {
	project(t, "a=\x7fELF\x00\x01", "b=\xff\xfea\x00\n\x00", "c=text\n")
	e := openTest(t, "a", "b", "c")
	for i, hex := range []bool{true, false, false} {
		if got := e.docs[i].hex != nil; got != hex {
			t.Errorf("%s in hex: %v", e.docs[i].Name(), got)
		}
	}
	feed(t, e, ":open a<ret>:xxd<ret>:w<ret>")
	if got := onDisk(t, "a"); got != "\x7fELF\x00\x01" {
		t.Errorf("writing it as text gives %q", got)
	}
	defer func(n int) { hexLimit = n }(hexLimit)
	hexLimit = 4
	e = openTest(t, "a")
	if msg, _ := e.Status(); e.view.doc.hex != nil || !strings.Contains(msg, "too large") {
		t.Errorf("one that is too large says %q", msg)
	}
}

// With much after it, what is added stays in its row until the file is written.
func TestHexTail(t *testing.T) {
	defer func(n int) { hexTail = n }(hexTail)
	hexTail = 32
	data := strings.Repeat("0123456789abcdef", 10)
	e := inHex(t, data, "")
	feed(t, e, "i00<esc>jjvld")
	checkHex(t, e)
	h := e.view.doc.hex
	if !h.stale || h.starts[1] != 17 {
		t.Errorf("stale is %v, and the second row begins at %d", h.stale, h.starts[1])
	}
	feed(t, e, "u")
	checkHex(t, e)
	feed(t, e, "U:w<ret>")
	checkHex(t, e)
	if h.stale || onDisk(t, "a") != string(h.data) || len(h.data) != 160 {
		t.Errorf("wrote %q, stale %v", onDisk(t, "a"), h.stale)
	}
	feed(t, e, "uuu")
	checkHex(t, e)
	if hexBytes(e) != data || h.stale {
		t.Errorf("undo gives %q, stale %v", h.data, h.stale)
	}
}

func TestHexReload(t *testing.T) {
	e := inHex(t, "a\x00b", "")
	if err := os.WriteFile("a", []byte("a\x00bcd"), 0o644); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":reload<ret>")
	checkHex(t, e)
	if hexBytes(e) != "a\x00bcd" || e.view.doc.Modified() {
		t.Errorf("read again it is %q", hexBytes(e))
	}
	feed(t, e, "u")
	checkHex(t, e)
	if hexBytes(e) != "a\x00b" || !e.view.doc.Modified() {
		t.Errorf("undo gives %q", hexBytes(e))
	}
}

// What is kept of a file is its text, also if it was in hex.
func TestHexRecovery(t *testing.T) {
	project(t, "a=a\x00b")
	dir := t.TempDir()
	open := func() session {
		e := start(t, dir, allOn, "a")
		e.settle()
		return e
	}
	e := open()
	feed(t, e.Editor, "rf")
	e.crash()
	e = open()
	if e.view.doc.hex == nil || e.view.doc.unsaved == nil {
		t.Fatal("nothing was found to recover")
	}
	feed(t, e.Editor, ":recover<ret>")
	if got := e.view.doc.text.String(); got != "\xf1\x00b" {
		t.Errorf("recovered %q", got)
	}
	e.close()
}

func TestHexPlaces(t *testing.T) {
	x := &hexView{layout: hexdump.Layout{Group: 4, Row: 6, Little: true}}
	data := []byte("abcdefghijk")
	x.setBase(text.New(x.layout.Dump(0, data)), data)
	for at := range data {
		for _, c := range []hexColumn{digitColumn, textColumn} {
			if got := x.where(x.place(hexPlace{at, c, 0})); got != (hexPlace{at, c, 0}) {
				t.Errorf("byte %d in %d is at %+v", at, c, got)
			}
		}
	}
}

// The file keeps its encoding, and the cursor its character.
func TestHexEncodings(t *testing.T) {
	for _, c := range []struct{ data, keys, want string }{
		{"a\xe9\xe8\n", "llgxrX", "a\xe9X\n"},
		{"\xff\xfea\x00\xe9\x00b\x00", "llr7", "\xff\xfea\x00\xe9\x00r\x00"},
		{"\xef\xbb\xbfa\xc3\xa9b", "llgxrX", "\xef\xbb\xbfa\xc3\xa9X"},
	} {
		project(t, "a="+c.data)
		e := openTest(t, "a")
		d := e.view.doc
		enc := d.Encoding()
		keys := strings.Split(c.keys, "gx")
		if len(keys) == 1 {
			keys = []string{"ll", "r7"}
		} else {
			keys[1] = "gx" + keys[1]
		}
		feed(t, e, keys[0]+":xxd<ret>"+keys[1])
		checkHex(t, e)
		feed(t, e, ":w<ret>")
		if got := onDisk(t, "a"); got != c.want {
			t.Errorf("%q in %q wrote %q, want %q", c.keys, c.data, got, c.want)
		}
		feed(t, e, ":xxd<ret>")
		if d.Encoding() != enc || d.Modified() {
			t.Errorf("%q is in %s now, and was in %s", c.data, d.Encoding(), enc)
		}
		if at := e.view.sel.Primary().Cursor(d.text); d.text.Line(at) != 0 || Column(d.text, at, tabWidth) != 2 {
			t.Errorf("%q: the cursor is at %d", c.data, at)
		}
	}
}

func TestHexSplits(t *testing.T) {
	project(t, "a=one\ntwo\nthree\n")
	e := openTest(t, "a")
	d := e.view.doc
	feed(t, e, "jj:vsplit<ret>ggl:xxd<ret>")
	for i, want := range []int{8, 1} {
		if x := d.hex.where(e.views[i].sel.Primary().Cursor(d.text)); x.at != want {
			t.Errorf("view %d is at byte %d, want %d", i, x.at, want)
		}
	}
	feed(t, e, "i00<esc>:w b<ret>")
	checkHex(t, e)
	if x := d.hex.where(e.views[0].sel.Primary().Cursor(d.text)); x.at != 9 {
		t.Errorf("the other view is at byte %d, want 9", x.at)
	}
	if a, b := onDisk(t, "a"), onDisk(t, "b"); a != "one\ntwo\nthree\n" || b != "o\x00ne\ntwo\nthree\n" {
		t.Errorf("wrote %q and %q", a, b)
	}
}

func TestCompleteXxd(t *testing.T) {
	project(t, "a=x")
	e := openTest(t, "a")
	feed(t, e, ":xxd -")
	items, _ := e.prompt.Menu()
	if len(items) != 5 || items[0] != "-g  bytes in a group: 1, 2, 4 or 8 (now 2)" {
		t.Errorf("the menu has %q", items)
	}
	feed(t, e, "g ")
	if items, _ = e.prompt.Menu(); strings.Join(items, " ") != "1 2 4 8" {
		t.Errorf("after -g the menu has %q", items)
	}
}

// Bytes that are not of the file's encoding give it another one, until they are undone.
func TestHexUndoEncoding(t *testing.T) {
	project(t, "a=\xc3\xa9b\n")
	e := openTest(t, "a")
	d := e.view.doc
	was := d.Encoding()
	feed(t, e, ":xxd<ret>ggllllllllllrf:xxd<ret>")
	if d.Encoding() == was || !d.Modified() {
		t.Errorf("%q is in %s", d.text, d.Encoding())
	}
	other := d.Encoding()
	feed(t, e, "u")
	if d.text.String() != "éb\n" || d.Encoding() != was || d.Modified() {
		t.Errorf("undo gives %q in %s", d.text, d.Encoding())
	}
	feed(t, e, "U")
	if d.Encoding() != other {
		t.Errorf("done again it is in %s", d.Encoding())
	}
	feed(t, e, "u:w!<ret>")
	if got := onDisk(t, "a"); got != "\xc3\xa9b\n" {
		t.Errorf("it wrote %q", got)
	}
}

func TestHexRecoveryDuringInsert(t *testing.T) {
	for _, tail := range []string{"", "4", "44"} {
		t.Run("tail"+tail, func(t *testing.T) {
			project(t, "a=a\x00b")
			dir := t.TempDir()
			s := start(t, dir, allOn, "a")
			s.settle()
			feed(t, s.Editor, "i414243")
			before := s.view.doc.text.String()
			s.KeepRecovery()
			s.store.Sync()
			if s.mode != Insert || s.view.doc.text.String() != before {
				t.Fatal("recovery disturbed the edit")
			}
			feed(t, s.Editor, tail)
			s.crash()

			s = start(t, dir, allOn, "a")
			defer s.close()
			s.settle()
			if err := s.recover("", false); err != nil {
				t.Fatal(err)
			}
			want := "ABC"
			if tail == "44" {
				want += "D"
			}
			s.want(want+"a\x00b", true)
			feed(t, s.Editor, "u")
			s.want("a\x00b", false)
		})
	}
}

func TestHexRecoveryHalfByte(t *testing.T) {
	for _, tc := range []struct{ name, before, after string }{
		{"first", "", "i4142434"},
		{"older", "i41<esc>", "i4243<esc>i4"},
		{"pending", "i41", "42434"},
		{"inserted within byte", "i414243", "<left>4"},
		{"moved after insertion", "i414243", "<left>4<right>"},
		{"inserted between bytes", "i414243", "<left><left>5<right><right>"},
		{"continued after interruption", "i414243", "<left>4<right>55"},
		{"moved after trailing digit", "i41", "42434<left>"},
		{"invalid", "i414243", "z"},
		{"invalid after layout", "i41<esc>", "i4243<esc>iz"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project(t, "a=a\x00b")
			dir := t.TempDir()
			s := start(t, dir, allOn, "a")
			s.settle()
			if tc.before != "" {
				feed(t, s.Editor, tc.before)
				s.KeepRecovery()
				s.store.Sync()
			}
			feed(t, s.Editor, tc.after)
			s.crash()
			s = start(t, dir, allOn, "a")
			defer s.close()
			s.settle()
			if err := s.recover("", false); err != nil {
				t.Fatal(err)
			}
			s.want("ABCa\x00b", true)
		})
	}
}

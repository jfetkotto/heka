package lsp

import (
	"math/rand"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

func TestSeen(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", ""},
		{"a\né🙂\n", "a\né🙂\n"},
		{"a\r\nb\r\n", "a\r\nb\r\n"},
		{"a\rb\r\r\n\r", "a b \r\n "},
		{"\xe9é\xc3 \xa9", "?é? ?"},
	} {
		if got := Seen(c.in); got != c.want || len(got) != len(c.in) {
			t.Errorf("of %q it has %q, want %q", c.in, got, c.want)
		}
	}
}

// placeOf is where a position is for a server that goes by the protocol alone: lines end in \n,
// \r\n or \r.
func placeOf(s string, p Position, enc Encoding) int {
	at := 0
	for range p.Line {
		at += strings.IndexAny(s[at:], "\r\n") + 1
		if s[at-1] == '\r' && at < len(s) && s[at] == '\n' {
			at++
		}
	}
	units := 0
	for i, c := range s[at:] {
		if units == p.Character {
			return at + i
		}
		if enc == UTF8 {
			units += utf8.RuneLen(c)
		} else {
			units += len(utf16.Encode([]rune{c}))
		}
	}
	return len(s)
}

// Whatever is in a text, a server that is told of the changes has it as if it were opened anew, and
// positions are the same for both.
func TestChangesOfAnyText(t *testing.T) {
	pieces := []string{"a", "b", " ", "é", "🙂", "\n", "\r", "\r\n", "\xe9", "\xc3", "\xa9", "\xf0\x9f", "\x99", "\x82"}
	r := rand.New(rand.NewSource(1))
	random := func(n int) string {
		var sb strings.Builder
		for range r.Intn(n + 1) {
			sb.WriteString(pieces[r.Intn(len(pieces))])
		}
		return sb.String()
	}
	for range 30_000 {
		old := text.New(random(12))
		var changes []edit.Change
		for at := 0; at <= old.Len() && len(changes) < 3; {
			from := at + r.Intn(old.Len()-at+1)
			to := min(from+r.Intn(4), old.Len())
			changes = append(changes, edit.Change{From: from, To: to, Text: random(3)})
			at = to + 1
		}
		c, err := edit.NewChangeSet(old.Len(), changes...)
		if err != nil {
			t.Fatal(err)
		}
		now := c.Apply(old)
		for _, enc := range []Encoding{UTF8, UTF16} {
			got := Seen(old.String())
			for _, x := range enc.changes(old, now, c) {
				got = got[:placeOf(got, x.Range.Start, enc)] + x.Text + got[placeOf(got, x.Range.End, enc):]
			}
			want := Seen(now.String())
			if got != want {
				t.Fatalf("after %+v in %q (%d) the server has %q, want %q", changes, old.String(), enc, got, want)
			}
			for off := range want {
				if want[off] == '\n' && off > 0 && want[off-1] == '\r' {
					continue // inside of the end of a line
				}
				p := enc.Position(now, off)
				if at, back := placeOf(want, p, enc), enc.Offset(now, p); at != off || back != off {
					t.Fatalf("offset %d of %q (%d) is %v, which is %d for a server and %d here", off, now.String(), enc, p, at, back)
				}
			}
		}
	}
}

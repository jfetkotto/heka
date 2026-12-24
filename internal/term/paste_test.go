package term

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

// takenOf returns what ultraviolet gets of parts that come right after each other, with each
// paste in place of its number.
func takenOf(parts ...string) string {
	p := &pastes{}
	for _, s := range parts {
		p.take([]byte(s))
	}
	if p.unsure() {
		p.settle()
	}
	number := regexp.MustCompile(regexp.QuoteMeta(pasteStart) + `(\d+)` + regexp.QuoteMeta(pasteEnd))
	return number.ReplaceAllStringFunc(string(p.out), func(s string) string {
		ev, ok := p.event(number.FindStringSubmatch(s)[1])
		return fmt.Sprintf("<%s %v>", ev, ok)
	})
}

func TestPastes(t *testing.T) {
	for in, want := range map[string]string{
		"ab\x1b[A":                "ab\x1b[A",
		"\x1b[200~plain\x1b[201~": "<plain true>",
		"a\x1b[200~1\x1b[201~b\x1b[200~\x1b[201~": "a<1 true>b< true>",
		"\x1b[200~a\r\nb\rc\nd\x1b[201~":          "<a\nb\nc\nd true>",
		// What would be keys, or the start of a sequence that does not end.
		"\x1b[200~a\x1b]0;title\x1b[201~x":             "<a\x1b]0;title true>x",
		"\x1b[200~a\x1bPq\x1b[31m\x1b[M\x1b[201~x":     "<a\x1bPq\x1b[31m\x1b[M true>x",
		"\x1b[200~\x1b[200~\x1b[20\x1b\x1b[201~\x1b[A": "<\x1b[200~\x1b[20\x1b true>\x1b[A",
		// What is no text still shows that there was something.
		"\x1b[200~a\ufffdb\xffc\x1b[201~": "<a\ufffdb\ufffdc true>",
		// Keys that begin like the mark.
		"\x1b[2~\x1b[20~\x1b[200u\x1b\x1b[20;5R": "\x1b[2~\x1b[20~\x1b[200u\x1b\x1b[20;5R",
		"a\x1b[201~b":                            "a\x1b[201~b",
		// At the end they are given on as what they are then.
		"a\x1b": "a\x1b[27u", "\x1b[": "\x1b[91;3u",
		// The first of two is one as well, but it can also be alt.
		"\x1b\x1b": "\x1b[27u\x1b[27u", "\x1b\x1b\x1b\x1b": strings.Repeat("\x1b[27u", 4),
		"\x1b\x1b[A": "\x1b\x1b[A", "\x1b\x1b\x1b[A": "\x1b[27u\x1b\x1b[A",
	} {
		if got := takenOf(in); got != want {
			t.Errorf("of %q it gets %q, want %q", in, got, want)
		}
	}
}

// Wherever the line cuts what is sent, the same comes out of it.
func TestPastesInParts(t *testing.T) {
	const sent = "a\x1b[200~1\x1b]0;\r\n\x1b[20\x1b[201~\x1b[2~\x1b\x1b[200~\xe6\xbc\xa2\x1b[201~b\x1b[A"
	const want = "a<1\x1b]0;\n\x1b[20 true>\x1b[2~\x1b<漢 true>b\x1b[A"
	check := func(parts ...string) {
		t.Helper()
		if got := takenOf(parts...); got != want {
			t.Errorf("in parts %q it gets %q, want %q", parts, got, want)
		}
	}
	var each []string
	for i := range len(sent) {
		each = append(each, sent[i:i+1])
		for j := i; j <= len(sent); j++ {
			check(sent[:i], sent[i:j], sent[j:])
		}
	}
	check(each...)
}

// Pastes among keys that look like them keep their text and their place.
func TestPastesAtRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	bits := []string{"a", "漢", "\x1b[A", "\r", "~", "1", "\x1b[2~", "\x1b", "[", "2", "0"}
	for range 1000 {
		var sent, want strings.Builder
		for range r.IntN(30) {
			var s strings.Builder
			for range r.IntN(8) {
				s.WriteString(bits[r.IntN(len(bits))])
			}
			if keys := s.String() + "x"; r.IntN(2) == 0 {
				sent.WriteString(keys)
				for strings.Contains(keys, "\x1b\x1b\x1b") {
					keys = strings.Replace(keys, "\x1b\x1b\x1b", "\x1b[27u\x1b\x1b", 1)
				}
				want.WriteString(keys)
			} else {
				sent.WriteString(pasteStart + s.String() + pasteEnd)
				fmt.Fprintf(&want, "<%s true>", newlines.Replace(s.String()))
			}
		}
		var parts []string
		for s := sent.String(); s != ""; {
			n := min(1+r.IntN(40), len(s))
			parts, s = append(parts, s[:n]), s[n:]
		}
		if got := takenOf(parts...); got != want.String() {
			t.Fatalf("of %q it gets\n%q, want\n%q", parts, got, want.String())
		}
	}
}

// readEvents returns the events of what a terminal sends, with a pause after each part that is
// longer than one waits for the rest of a key.
func readEvents(t *testing.T, parts ...string) (events []Event) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	in, err := newInput(r)
	if err != nil {
		t.Fatal(err)
	}
	defer in.release()
	reader := uv.NewTerminalReader(in, "xterm-256color")
	reader.EscTimeout = uv.DefaultEventTimeout
	ch, done := make(chan uv.Event), make(chan struct{})
	go func() {
		defer close(ch)
		_ = reader.StreamEvents(context.Background(), ch)
	}()
	go func() {
		defer close(done)
		for ev := range ch {
			if out, ok := in.event(ev); ok {
				events = append(events, out)
			}
		}
	}()
	for _, s := range parts {
		if _, err := w.WriteString(s); err != nil {
			t.Fatal(err)
		}
		time.Sleep(uv.DefaultEventTimeout * 5 / 2)
	}
	w.Close()
	<-done
	return events
}

func TestPasteEvents(t *testing.T) {
	key := func(s string) Event { return KeyEvent{Key{[]rune(s)[0], 0}, s} }
	escape, bracket := KeyEvent{Key: Key{KeyEscape, 0}}, KeyEvent{Key: Key{'[', Alt}}
	big := strings.Repeat("some text\r", 20_000)
	for name, c := range map[string]struct {
		parts []string
		want  []Event
	}{
		"whole":                {[]string{"a\x1b[200~b\x1b[201~c"}, []Event{key("a"), PasteEvent("b"), key("c")}},
		"without an end in it": {[]string{"\x1b[200~a\x1b]0;b\x1b[201~", "c"}, []Event{PasteEvent("a\x1b]0;b"), key("c")}},
		"late in the end mark": {[]string{"\x1b[200~a\x1b[20", "1~", "c"}, []Event{PasteEvent("a"), key("c")}},
		"late in the start":    {[]string{"\x1b[200", "~a\x1b[201~c"}, []Event{PasteEvent("a"), key("c")}},
		"late in a character":  {[]string{"\x1b[200~\xe6\xbc", "\xa2\x1b[201~c"}, []Event{PasteEvent("漢"), key("c")}},
		"late after an escape": {[]string{"\x1b", "[200~a\x1b[201~c"}, []Event{escape, PasteEvent("a"), key("c")}},
		"late after a bracket": {[]string{"\x1b[", "200~a\x1b[201~c"}, []Event{bracket, PasteEvent("a"), key("c")}},
		"large":                {[]string{"\x1b[200~" + big + "\x1b[201~c"}, []Event{PasteEvent(strings.ReplaceAll(big, "\r", "\n")), key("c")}},
		"no start":             {[]string{"a\x1b[201~c"}, []Event{key("a"), key("c")}},
		"escape twice":         {[]string{"\x1b\x1b", "\x1b\x1b\x1b", "\x1b\x1b[A"}, []Event{escape, escape, escape, escape, escape, KeyEvent{Key: Key{KeyUp, Alt}}}},
		"typed":                {[]string{"\x1b", "[", "2", "0", "0", "~", "c"}, []Event{escape, key("["), key("2"), key("0"), key("0"), key("~"), key("c")}},
		"keys":                 {[]string{"a\x1b", "\x1b[", "\x1b[A\x1bx"}, []Event{key("a"), escape, bracket, KeyEvent{Key: Key{KeyUp, 0}}, KeyEvent{Key: Key{'x', Alt}}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := readEvents(t, c.parts...); !slices.Equal(got, c.want) {
				t.Errorf("%.200q is %.200q, want %.200q", c.parts, got, c.want)
			}
		})
	}
}

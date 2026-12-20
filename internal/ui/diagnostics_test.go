package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/lsp/lsptest"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

func TestDrawDiagnostics(t *testing.T) {
	t.Chdir(t.TempDir())
	file, err := filepath.Abs("a.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("one two\nthree\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	one := func(severity int, message string, line, from, to int) string {
		return fmt.Sprintf(`{"severity":%d,"message":%q,"range":{"start":{"line":%d,"character":%d},"end":{"line":%[3]d,"character":%[5]d}}}`, severity, message, line, from, to)
	}
	found := fmt.Sprintf(`{"uri":%q,"diagnostics":[%s,%s,%s]}`, lsp.URI(file), one(1, "bad", 0, 4, 7), one(2, "so so", 1, 0, 5), one(1, "worse", 2, 0, 4))
	ed := editor.New(noClipboard{}, nil, editor.Options{Servers: []lsp.Server{{Name: "test", Languages: []string{"go"}, Command: lsptest.Command("publish=" + found)}}})
	defer ed.StopServers()
	if err := ed.Open(file); err != nil {
		t.Fatal(err)
	}
	ed.Resize(60, 10)
	keys(t, ed, "j", "M", "a", "k")
	for limit := time.After(20 * time.Second); len(ed.View().Doc().Diagnostics()) == 0; {
		select {
		case m := <-ed.Messages():
			ed.Handle(m)
		case <-limit:
			t.Fatal("nothing is found")
		}
	}
	keys(t, ed, "l") // for the message about the mark to go
	s := term.NewScreen(60, 10)
	draw(s, ed, plainLook)
	red, yellow := plainLook.severities[lsp.Error].plain.Fg, plainLook.severities[lsp.Warning].plain.Fg
	if red == yellow || red == 0 {
		t.Fatalf("the colours are %x and %x", red, yellow)
	}
	for _, c := range []struct {
		x, y int
		text string
		fg   term.Color
	}{{0, 0, "●", red}, {0, 1, "a", yellow}, {0, 2, "●", red}, {0, 9, "b", red}} {
		if got := s.Cell(c.x, c.y); got.Text != c.text || got.Style.Fg != c.fg {
			t.Errorf("at %d,%d is %q in %x, want %q in %x", c.x, c.y, got.Text, got.Style.Fg, c.text, c.fg)
		}
	}
	if a, b := s.Cell(5+3, 0).Style.Underline, s.Cell(5+4, 0).Style.Underline; a != term.NoUnderline || b == term.NoUnderline {
		t.Errorf("the underline is wrong: %v before and %v in it", a, b)
	}
	if !strings.Contains(s.String(), " ● 2 ● 1 │ go ") {
		t.Errorf("the counts are not in\n%s", s)
	}

	// The messages are after the lines, but not where there is typing.
	look := *plainLook
	row := func(y int) string { return strings.TrimRight(strings.Split(s.String(), "\n")[y], " ") }
	inline := func(when config.InlineDiagnostics, want ...string) {
		t.Helper()
		look.found.Inline = when
		s = term.NewScreen(60, 10)
		draw(s, ed, &look)
		for y, w := range want {
			if got := row(y); !strings.HasSuffix(got, w) {
				t.Errorf("line %d is %q, want it to end in %q", y, got, w)
			}
		}
	}
	inline(config.InlineAlways, "one two  ● bad", "three  ● so so", "four  ● worse")
	inline(config.InlineCursor, "one two  ● bad", "three", "four")
	inline(config.InlineNever, "one two", "three", "four")
	keys(t, ed, "i")
	inline(config.InlineAlways, "one two", "three  ● so so", "four  ● worse")
	keys(t, ed, "esc")
	s = term.NewScreen(22, 10)
	look.found.Inline = config.InlineAlways
	draw(s, ed, &look)
	if got := row(0); !strings.HasSuffix(got, "one two") {
		t.Errorf("without room there is %q", got)
	}

	// All of it can be turned off.
	cfg := config.Default().Editor
	cfg.Diagnostics = config.Diagnostics{Error: "E", Warning: "W", Info: "I", Hint: "H"}
	theme, err := config.LoadTheme("", "zenbones")
	if err != nil {
		t.Fatal(err)
	}
	s = term.NewScreen(60, 10)
	draw(s, ed, newLook(theme, cfg))
	if got := s.String(); strings.Contains(got, "●") || strings.Contains(got, "bad") || !strings.Contains(got, "E 2 W 1") || s.Cell(9, 0).Style.Underline != term.NoUnderline {
		t.Errorf("turned off there is\n%s", got)
	}
	for _, name := range config.Themes("") {
		l := lookOf("", name)
		draw(term.NewScreen(60, 20), ed, l)
		for sev := lsp.Error; sev <= lsp.Hint; sev++ {
			if st := l.severities[sev]; st.plain.Fg == l.text.Bg || st.under.Underline == term.NoUnderline && st.under.Fg == 0 && st.under.Bg == 0 {
				t.Errorf("%s: an %v does not show: %+v", name, sev, st)
			}
		}
		if e, w := l.severities[lsp.Error].plain.Fg, l.severities[lsp.Warning].plain.Fg; e == w {
			t.Errorf("%s: errors and warnings have one colour", name)
		}
	}
}

func TestFoundByLine(t *testing.T) {
	at := func(from int, severity lsp.Severity) editor.Diagnostic {
		return editor.Diagnostic{Diagnostic: lsp.Diagnostic{Severity: severity}, From: from, To: from + 1}
	}
	got := byLine(text.New("ab\ncd\nef\n"), []editor.Diagnostic{at(0, 2), at(1, 1), at(2, 3), at(6, 4), at(8, 2), at(9, 1)})
	for line, want := range map[int][2]int{0: {1, 3}, 2: {2, 2}, 3: {1, 1}} {
		if o := got[line]; int(o.worst.Severity) != want[0] || o.count != want[1] {
			t.Errorf("line %d has %d, the worst is %d, want %v", line, o.count, o.worst.Severity, want)
		}
	}
	if len(got) != 3 {
		t.Errorf("%d lines have something, want 3", len(got))
	}
}

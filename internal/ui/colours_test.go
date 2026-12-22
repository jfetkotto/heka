package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

// inColour opens a file and waits for its colours.
func inColour(t testing.TB, name, s string) *editor.Editor {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	ed := editor.New(noClipboard{}, nil, editor.Options{})
	if err := ed.Open(name); err != nil {
		t.Fatal(err)
	}
	for len(ed.Views()[0].Doc().Highlights(0, 100)) == 0 {
		select {
		case m := <-ed.Messages():
			ed.Handle(m)
		case <-time.After(time.Minute):
			t.Fatal("it has no colours")
		}
	}
	return ed
}

func codeLook(t testing.TB, theme string, f func(*config.Editor)) *look {
	t.Helper()
	th, err := config.LoadTheme("", theme)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Editor
	f(&cfg)
	return newLook(th, cfg)
}

func TestRainbowBrackets(t *testing.T) {
	ed := inColour(t, "a.go", "package a\n\nvar x = f(g[(1)], \"(\")\n")
	s := term.NewScreen(40, 6)
	fg := func(l *look, x int) term.Color {
		draw(s, ed, l)
		return s.Cell(ed.Views()[0].Gutter+x, 2).Style.Fg
	}
	on := codeLook(t, "nord", func(c *config.Editor) { c.RainbowBrackets = true })
	off := codeLook(t, "nord", func(*config.Editor) {})
	depths := map[int]int{9: 0, 11: 1, 12: 2, 14: 2, 15: 1, 21: 0}
	for x, depth := range depths {
		if got, want := fg(on, x), on.rainbow[depth].Fg; got != want {
			t.Errorf("the bracket at %d has %v, want %v", x, got, want)
		}
		if fg(off, x) != fg(off, 9) {
			t.Errorf("the bracket at %d has a colour of its own though it is off", x)
		}
	}
	if fg(on, 19) != fg(off, 19) {
		t.Error("the one in a string has a colour of its own")
	}
}

// BenchmarkColours draws a large file in its middle, with what is found out for each draw.
func BenchmarkColours(b *testing.B) {
	src := "module m;\n" + strings.Repeat("  always_ff @(posedge clk) begin a[1] <= {b, c[2:0]}; end // TODO: check\n", 20_000) + "endmodule\n"
	ed := inColour(b, "a.sv", src)
	s := term.NewScreen(200, 60)
	for _, k := range "10000G" {
		key, _ := term.ParseKey(string(k))
		ed.HandleKey(term.KeyEvent{Key: key, Text: string(k)})
	}
	for _, c := range []struct {
		name string
		f    func(*config.Editor)
	}{
		{"plain", func(c *config.Editor) { c.TodoWords = nil }},
		{"todo", func(*config.Editor) {}},
		{"rainbow", func(c *config.Editor) { c.RainbowBrackets = true }},
	} {
		l := codeLook(b, "nord", c.f)
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				draw(s, ed, l)
			}
		})
	}
}

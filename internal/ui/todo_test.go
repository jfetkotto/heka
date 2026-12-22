package ui

import (
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/term"
)

// In every theme the words are bold and have the colours that were asked for.
func TestTodoColours(t *testing.T) {
	for _, name := range config.Themes("") {
		l := codeLook(t, name, func(c *config.Editor) {
			c.TodoWords = append(c.TodoWords, []any{"HACK", "warning"}, []any{"NOTE", "keyword"}, []any{"GONE", "no.such"})
		})
		want := map[string]term.Color{
			"TODO": l.severities[lsp.Info].plain.Fg, "FIXME": l.severities[lsp.Error].plain.Fg, "XXX": l.severities[lsp.Error].plain.Fg,
			"HACK": l.severities[lsp.Warning].plain.Fg, "GONE": l.severities[lsp.Info].plain.Fg,
		}
		if c, err := l.theme.Colour("keyword"); err == nil {
			want["NOTE"] = c
		}
		for word, fg := range want {
			if s, ok := l.scope(editor.TodoScope + word); !ok || s.Attrs&term.Bold == 0 || s.Fg == 0 || s.Fg != fg {
				t.Errorf("%s: %s is %+v, want %v", name, word, s, fg)
			}
		}
	}
}

package ui

import (
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/term"
)

// In every theme the words are bold and have a colour of their own.
func TestTodoColours(t *testing.T) {
	for _, name := range config.Themes("") {
		theme, err := config.LoadTheme("", name)
		if err != nil {
			t.Fatal(err)
		}
		l := newLook(theme, config.Default().Editor)
		comment := l.theme.Style("comment").Over(l.text)
		for scope, sev := range map[string]lsp.Severity{editor.TodoScope: lsp.Info, editor.FixmeScope: lsp.Error} {
			s, ok := l.scope(scope)
			if !ok || s.Attrs&term.Bold == 0 || s.Fg == 0 {
				t.Errorf("%s: %s is %+v", name, scope, s)
			}
			if s.Fg == comment.Fg && s.Fg != l.severities[sev].plain.Fg {
				t.Errorf("%s: %s looks as any comment", name, scope)
			}
		}
	}
}

package config

import (
	"fmt"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/term"
)

// IndentGuides are lines in the indentation of the text, one for each level.
type IndentGuides struct {
	Show   bool   `toml:"show"`
	Symbol string `toml:"symbol"`
}

// Rulers are lines down the whole view, to see which lines are too long.
type Rulers struct {
	Show bool `toml:"show"`
	// Columns has how long a line can be without reaching each ruler.
	Columns []int `toml:"columns"`
	// Symbol can be a space, for a column of another background.
	Symbol string `toml:"symbol"`
}

// VisibleTabs shows where there are tabs in the text.
type VisibleTabs struct {
	Show   bool   `toml:"show"`
	Symbol string `toml:"symbol"`
}

// check returns an error for a symbol that does not fit in one cell, as
// everything after it on the screen would move, and for a ruler that is
// nowhere.
func (e *Editor) check() error {
	for _, s := range []struct{ name, symbol string }{
		{"indent-guides", e.IndentGuides.Symbol},
		{"rulers", e.Rulers.Symbol},
		{"visible-tabs", e.VisibleTabs.Symbol},
	} {
		// A control character is drawn as something else, and so is width 1.
		c, _ := utf8.DecodeRuneInString(s.symbol)
		if c < ' ' || c == utf8.RuneError || term.NewScreen(9, 1).Text(0, 0, 9, s.symbol, term.Style{}) != 1 {
			return fmt.Errorf("editor.%s.symbol: %q is not one symbol that is one column wide", s.name, s.symbol)
		}
	}
	for _, n := range e.Rulers.Columns {
		if n < 1 {
			return fmt.Errorf("editor.rulers.columns: there is no column %d", n)
		}
	}
	return e.Statusline.check()
}

package config

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/picker"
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

// Diagnostics is how to show what language servers find.
type Diagnostics struct {
	Gutter    bool `toml:"gutter"`
	Underline bool `toml:"underline"`
	// Message shows what was found at the cursor in the last line of the screen.
	Message bool `toml:"message"`
	// Inline shows it after the line that it is about.
	Inline InlineDiagnostics `toml:"inline"`

	Error   string `toml:"error"`
	Warning string `toml:"warning"`
	Info    string `toml:"info"`
	Hint    string `toml:"hint"`
}

// InlineDiagnostics says which lines have what was found in them after their text,
// written as always, cursor or never.
type InlineDiagnostics int

const (
	InlineNever  InlineDiagnostics = iota
	InlineCursor                   // only the line that the cursor is on
	InlineAlways
)

func (i *InlineDiagnostics) UnmarshalText(b []byte) error {
	switch string(b) {
	case "always":
		*i = InlineAlways
	case "cursor":
		*i = InlineCursor
	case "never":
		*i = InlineNever
	default:
		return fmt.Errorf("%q does not say when to show it: there are always, cursor and never", b)
	}
	return nil
}

// Folding is what can be folded, and how that looks.
type Folding struct {
	Markers     bool        `toml:"markers"`
	Marker      []string    `toml:"marker"`
	Syntax      bool        `toml:"syntax"`
	StartClosed StartClosed `toml:"start-closed"`
	Remember    bool        `toml:"remember"`
	Symbol      string      `toml:"symbol"`
}

// StartClosed is which folds are closed in a file that is opened.
type StartClosed int

const (
	CloseNone StartClosed = iota
	CloseMarkers
	CloseAll
)

func (c *StartClosed) UnmarshalText(b []byte) error {
	switch string(b) {
	case "none":
		*c = CloseNone
	case "markers":
		*c = CloseMarkers
	case "all":
		*c = CloseAll
	default:
		return fmt.Errorf("%q does not say what to close: there are none, markers and all", b)
	}
	return nil
}

// LineNumbers is how the lines are numbered.
type LineNumbers int

const (
	NumbersRelative LineNumbers = iota // how far from the cursor each is
	NumbersAbsolute
	NumbersOff
)

func (n *LineNumbers) UnmarshalText(b []byte) error {
	switch string(b) {
	case "relative":
		*n = NumbersRelative
	case "absolute":
		*n = NumbersAbsolute
	case "off":
		*n = NumbersOff
	default:
		return fmt.Errorf("%q does not say how to number lines: there are relative, absolute and off", b)
	}
	return nil
}

// Git is how changes since the last commit look.
type Git struct {
	Gutter       bool   `toml:"gutter"`
	Added        string `toml:"added"`
	Changed      string `toml:"changed"`
	Deleted      string `toml:"deleted"`
	Filler       string `toml:"filler"`
	BranchSymbol string `toml:"branch-symbol"`
	// BranchColours is whether the branch tells by its colour if there is anything to
	// commit, and BranchChanges whether it has how many lines have changed.
	BranchColours bool `toml:"branch-colours"`
	BranchChanges bool `toml:"branch-changes"`
	// Aliases are what short names stand for, without the git before it.
	Aliases map[string]string `toml:"aliases"`
	// TrustedRepositories are those whose own settings can name programs for git to run.
	TrustedRepositories []string `toml:"trusted-repositories"`
}

// defaultAliases are those that many people have in their shell, from oh-my-zsh.
func defaultAliases() map[string]string {
	return map[string]string{
		"gst":  "status",
		"gss":  "status -s",
		"ga":   "add",
		"gaa":  "add --all",
		"gc":   "commit",
		"gd":   "diff",
		"gds":  "diff --staged",
		"gf":   "fetch",
		"gl":   "pull",
		"gp":   "push",
		"gpf":  "push --force-with-lease",
		"gb":   "branch",
		"gba":  "branch --all",
		"gco":  "checkout",
		"gsw":  "switch",
		"gswc": "switch --create",
		"gm":   "merge",
		"grb":  "rebase",
		"gsta": "stash push",
		"gstp": "stash pop",
		"gstl": "stash list",
		"glog": "log --oneline --decorate --graph",
	}
}

// Picker is how the lists to choose from look.
type Picker struct {
	Preview PreviewPlace `toml:"preview"`
}

// PreviewPlace is where to show what is chosen in a list.
type PreviewPlace int

const (
	PreviewRight PreviewPlace = iota
	PreviewBelow
)

func (p *PreviewPlace) UnmarshalText(b []byte) error {
	switch string(b) {
	case "right":
		*p = PreviewRight
	case "below":
		*p = PreviewBelow
	default:
		return fmt.Errorf("%q is no place for the preview: there are right and below", b)
	}
	return nil
}

// Completion is when to help with what is being typed.
type Completion struct {
	Auto             bool `toml:"auto"`
	Length           int  `toml:"length"`
	Documentation    bool `toml:"documentation"`
	SignatureHelp    bool `toml:"signature-help"`
	Snippets         bool `toml:"snippets"`
	Paths            bool `toml:"paths"`
	Words            bool `toml:"words"`
	WordsLength      int  `toml:"words-length"`
	Replace          bool `toml:"replace"`
	CommitCharacters bool `toml:"commit-characters"`
}

// InlayHints is what to show in the text of what a language server knows about it.
type InlayHints struct {
	Show       bool `toml:"show"`
	Parameters bool `toml:"parameters"`
	Types      bool `toml:"types"`
	Length     int  `toml:"length"`
}

// ColourPreviews shows colours that are in the text, such as #ff0000.
type ColourPreviews struct {
	Show   bool   `toml:"show"`
	Symbol string `toml:"symbol"`
}

// check returns an error for a symbol that does not fit in one cell, as
// everything after it on the screen would move, and for a ruler that is
// nowhere.
func (e *Editor) check() error {
	if err := e.Xxd.Layout().Check(); err != nil {
		return fmt.Errorf("editor.xxd: %w", err)
	}
	for _, s := range []struct{ name, symbol string }{
		{"indent-guides.symbol", e.IndentGuides.Symbol},
		{"rulers.symbol", e.Rulers.Symbol},
		{"visible-tabs.symbol", e.VisibleTabs.Symbol},
		{"colour-previews.symbol", e.ColourPreviews.Symbol}, {"folding.symbol", e.Folding.Symbol},
		{"git.added", e.Git.Added}, {"git.changed", e.Git.Changed}, {"git.deleted", e.Git.Deleted}, {"git.filler", e.Git.Filler},
		{"diagnostics.error", e.Diagnostics.Error},
		{"diagnostics.warning", e.Diagnostics.Warning},
		{"diagnostics.info", e.Diagnostics.Info},
		{"diagnostics.hint", e.Diagnostics.Hint},
	} {
		// A control character is drawn as something else, and so is width 1.
		c, _ := utf8.DecodeRuneInString(s.symbol)
		if c < ' ' || c == utf8.RuneError || term.NewScreen(9, 1).Text(0, 0, 9, s.symbol, term.Style{}) != 1 {
			return fmt.Errorf("editor.%s: %q is not one symbol that is one column wide", s.name, s.symbol)
		}
	}
	for _, n := range e.Rulers.Columns {
		if n < 1 {
			return fmt.Errorf("editor.rulers.columns: there is no column %d", n)
		}
	}
	for _, m := range e.ProjectMarkers {
		// Every directory has these, so that the first one would do.
		if clean := filepath.Clean(m); clean == "." || clean == ".." || filepath.IsAbs(m) {
			return fmt.Errorf("editor.project-markers: %q is not the name of a file or directory", m)
		}
	}
	if e.TextWidth < 10 {
		return fmt.Errorf("editor.text-width: %d is too small, 10 is the least", e.TextWidth)
	}
	if e.ScrollOff < 0 || e.HScrollOff < 0 {
		return fmt.Errorf("editor.%s: it takes 0 at least", map[bool]string{true: "scrolloff", false: "hscrolloff"}[e.ScrollOff < 0])
	}
	for _, list := range e.ToggleWords {
		if len(list) < 2 {
			return fmt.Errorf("editor.toggle-words: %q has no other word to put in its place", list)
		}
		for i, w := range list {
			if w == "" || strings.ContainsAny(w, " \t\r\n") {
				return fmt.Errorf("editor.toggle-words: %q in %q is not one word", w, list)
			}
			if slices.Contains(list[:i], w) {
				return fmt.Errorf("editor.toggle-words: %q is in %q twice", w, list)
			}
		}
	}
	if _, err := e.Todo(); err != nil {
		return err
	}
	if _, err := picker.NewExclude(e.Exclude); err != nil {
		return fmt.Errorf("editor.exclude: %w", err)
	}
	if e.ExplorerWidth < 10 {
		return fmt.Errorf("editor.explorer-width: %d is too little, it takes 10 at least", e.ExplorerWidth)
	}
	if e.Completion.Length < 1 {
		return fmt.Errorf("editor.completion.length: %d is too little, it takes 1 at least", e.Completion.Length)
	}
	if e.Completion.WordsLength < 1 {
		return fmt.Errorf("editor.completion.words-length: %d is too little, it takes 1 at least", e.Completion.WordsLength)
	}
	m := e.Folding.Marker
	if len(m) != 2 || strings.TrimSpace(m[0]) == "" || strings.TrimSpace(m[1]) == "" || m[0] == m[1] {
		return fmt.Errorf("editor.folding.marker: %q is not a start and another end", m)
	}
	if e.InlayHints.Length < 1 {
		return fmt.Errorf("editor.inlay-hints.length: %d is too little, it takes 1 at least", e.InlayHints.Length)
	}
	return e.Statusline.check()
}

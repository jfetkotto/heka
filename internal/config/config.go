// Package config reads the user's settings.
package config

import (
	"encoding"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"

	"github.com/jfetkotto/heka/internal/hexdump"
	"github.com/jfetkotto/heka/internal/term"
)

// Config is what config.toml can have in it.
type Config struct {
	Theme  string `toml:"theme"`
	Editor Editor `toml:"editor"`
}

// Editor has the settings of the editor itself.
type Editor struct {
	RestorePosition bool `toml:"restore-position"`
	PersistentUndo  bool `toml:"persistent-undo"`

	AutoPairs bool `toml:"auto-pairs"`
	// ContinueComments starts a line after a comment with its sign.
	ContinueComments bool `toml:"continue-comments"`
	// TrimWhitespace removes spaces at the ends of lines, and blank lines at the
	// end of the file, when it is written.
	TrimWhitespace bool `toml:"trim-whitespace"`
	// AutoReload reads files again that something else has changed, unless there are
	// changes to them that are not written.
	AutoReload bool `toml:"auto-reload"`
	// SoftWrap has lines that are too long for the view go on in the next row.
	SoftWrap bool `toml:"soft-wrap"`
	// TextWidth is how many columns reflowed text takes.
	TextWidth int `toml:"text-width"`
	// ScrollOff is how many lines are kept in sight above and below the cursor.
	ScrollOff int `toml:"scrolloff"`
	// HScrollOff is how many columns are kept in sight left and right of the cursor.
	HScrollOff int `toml:"hscrolloff"`
	// EditorConfig has the .editorconfig files of a project go before the settings here.
	EditorConfig bool `toml:"editorconfig"`
	// TodoWords are highlighted in comments, and listed for the project. Each is a word with
	// its colour, or only a word: see Todo.
	TodoWords []any `toml:"todo-words"`
	// ToggleWords are lists of words that ctrl-a goes through.
	ToggleWords [][]string `toml:"toggle-words"`
	// RainbowBrackets colours brackets by how deep they are.
	RainbowBrackets bool `toml:"rainbow-brackets"`
	// LineNumbers is what is left of each line.
	LineNumbers LineNumbers `toml:"line-numbers"`
	// KeyHints shows what can follow the keys typed so far of a command.
	KeyHints bool `toml:"key-hints"`
	// SemanticHighlighting has colours from what language servers know of names.
	SemanticHighlighting bool `toml:"semantic-highlighting"`
	// SearchHighlights marks all matches of a search until esc.
	SearchHighlights bool `toml:"search-highlights"`
	// SymbolHighlights shows where else the name at the cursor is used.
	SymbolHighlights bool `toml:"symbol-highlights"`
	// LinkedEditing changes the other tag of an element with the one at the cursor.
	LinkedEditing bool `toml:"linked-editing"`

	// ProjectMarkers are the files or directories that the top of a project has.
	ProjectMarkers []string `toml:"project-markers"`
	// Exclude are patterns for what not to list or search in a project.
	Exclude []string `toml:"exclude"`
	// FollowSymlinks lists and searches what links in a project lead to.
	FollowSymlinks bool `toml:"follow-symlinks"`
	// ExplorerWidth is how many columns the tree of files has.
	ExplorerWidth int `toml:"explorer-width"`
	// ExplorerKeys shows below it what can be done there.
	ExplorerKeys bool `toml:"explorer-keys"`
	// ExplorerIcons is whether it has symbols for the kinds of files: see HasIcons.
	ExplorerIcons ShowIcons `toml:"explorer-icons"`

	CursorShape CursorShape `toml:"cursor-shape"`
	Bufferline  Bufferline  `toml:"bufferline"`
	Statusline  Statusline  `toml:"statusline"`

	SplitLines   SplitLines   `toml:"split-lines"`
	IndentGuides IndentGuides `toml:"indent-guides"`
	Rulers       Rulers       `toml:"rulers"`
	VisibleTabs  VisibleTabs  `toml:"visible-tabs"`
	Diagnostics  Diagnostics  `toml:"diagnostics"`
	Completion   Completion   `toml:"completion"`
	InlayHints   InlayHints   `toml:"inlay-hints"`

	ColourPreviews ColourPreviews `toml:"colour-previews"`
	Picker         Picker         `toml:"picker"`
	Folding        Folding        `toml:"folding"`
	Git            Git            `toml:"git"`
	Xxd            Xxd            `toml:"xxd"`
}

// Xxd is how files are laid out in hex.
type Xxd struct {
	Group          int  `toml:"group"`
	Row            int  `toml:"row"`
	LittleEndian   bool `toml:"little-endian"`
	DecimalOffsets bool `toml:"decimal-offsets"`
}

// Layout returns it as the options of xxd have it.
func (x Xxd) Layout() hexdump.Layout {
	return hexdump.Layout{Group: x.Group, Row: x.Row, Little: x.LittleEndian, Decimal: x.DecimalOffsets}
}

// CursorShape has the shape of the cursor in each mode.
type CursorShape struct {
	Normal Shape `toml:"normal"`
	Select Shape `toml:"select"`
	Insert Shape `toml:"insert"`
}

// Shape is a cursor shape, written as block, bar or underline.
type Shape term.CursorShape

func (s *Shape) UnmarshalText(b []byte) error {
	switch string(b) {
	case "block":
		*s = Shape(term.BlockCursor)
	case "bar":
		*s = Shape(term.BarCursor)
	case "underline":
		*s = Shape(term.UnderlineCursor)
	default:
		return fmt.Errorf("%q is not a cursor shape: there are block, bar and underline", b)
	}
	return nil
}

// Default returns the settings there are without a file.
func Default() Config {
	return Config{
		Theme: defaultTheme,
		Editor: Editor{
			RestorePosition:  true,
			PersistentUndo:   true,
			AutoPairs:        true,
			ContinueComments: true,
			TrimWhitespace:   true,
			EditorConfig:     true,
			AutoReload:       true,
			KeyHints:         true,

			SemanticHighlighting: true,
			SearchHighlights:     true,
			SymbolHighlights:     true,
			LinkedEditing:        true,

			ProjectMarkers: []string{".git"},
			ExplorerWidth:  32,
			ExplorerKeys:   true,
			Exclude:        []string{},

			CursorShape: CursorShape{
				Normal: Shape(term.BlockCursor),
				Select: Shape(term.UnderlineCursor),
				Insert: Shape(term.BarCursor),
			},
			Bufferline: defaultBufferline(),
			Statusline: defaultStatusline(),

			TextWidth:    80,
			ScrollOff:    5,
			LineNumbers:  NumbersRelative,
			TodoWords:    []any{[]any{"TODO", "info"}, []any{"FIXME", "error"}, []any{"XXX", "error"}},
			ToggleWords:  [][]string{{"true", "false"}, {"yes", "no"}, {"on", "off"}, {"posedge", "negedge"}, {"input", "output"}, {"1'b0", "1'b1"}},
			SplitLines:   SplitLines{Vertical: true},
			IndentGuides: IndentGuides{Show: true, Symbol: "│"},
			Rulers:       Rulers{Columns: []int{80}, Symbol: "│"},
			VisibleTabs:  VisibleTabs{Symbol: "→"},
			Diagnostics:  Diagnostics{Gutter: true, Underline: true, Message: true, Inline: InlineAlways, Error: "●", Warning: "●", Info: "●", Hint: "●"},
			Completion:   Completion{Auto: true, Length: 2, Documentation: true, SignatureHelp: true, Snippets: true, Paths: true, Words: true, WordsLength: 3, CommitCharacters: true},
			InlayHints:   InlayHints{Show: true, Parameters: true, Types: true, Length: 30},

			ColourPreviews: ColourPreviews{Show: true, Symbol: "■"},
			Folding:        Folding{Markers: true, Marker: []string{"{{{", "}}}"}, Syntax: true, StartClosed: CloseMarkers, Remember: true, Symbol: "⋯"},
			Git:            Git{Gutter: true, Added: "▎", Changed: "▎", Deleted: "▁", Filler: "╱", BranchColours: true, BranchChanges: true, Aliases: defaultAliases(), TrustedRepositories: []string{}},
			Xxd:            Xxd{Group: hexdump.Default.Group, Row: hexdump.Default.Row},
		},
	}
}

// Dir returns the directory the settings are in.
func Dir() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "heka"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	// Not what macOS has for this, but where terminal programs are looked for.
	return filepath.Join(home, ".config", "heka"), nil
}

// Load reads config.toml in a directory. The settings can be used also with
// an error, when they are the defaults: the editor is needed to mend the file.
func Load(dir string) (Config, error) {
	path := filepath.Join(dir, "config.toml")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), err
	}
	c := Default()
	if err := decode(data, &c); err != nil {
		return Default(), fmt.Errorf("config.toml:%w", err)
	}
	if err := c.Editor.check(); err != nil {
		return Default(), fmt.Errorf("config.toml: %w", err)
	}
	return c, nil
}

// decode reads TOML, and takes a key it does not know for a mistake. Errors
// start with the line.
func decode(data []byte, v any) error {
	d := toml.NewDecoder(strings.NewReader(string(data)))
	d.DisallowUnknownFields()
	err := d.Decode(v)
	var unknown *toml.StrictMissingError
	var bad *toml.DecodeError
	switch {
	case errors.As(err, &unknown) && len(unknown.Errors) > 0:
		e := unknown.Errors[0]
		line, _ := e.Position()
		return fmt.Errorf("%d: no such setting: %s", line, unknownName(data, &e))
	case errors.As(err, &bad):
		line, _ := bad.Position()
		return fmt.Errorf("%d: %s", line, strings.TrimPrefix(bad.Error(), "toml: "))
	case err != nil:
		return fmt.Errorf(" %w", err)
	}
	if err := checkNames(data, v); err != nil {
		return fmt.Errorf(" %w", err)
	}
	return nil
}

// unknownName returns the whole name of a setting that there is none of. The error has it without
// the tables that are written within a line, as rulers in rulers = { show = true }, and the
// setting alone could be one that there is elsewhere.
func unknownName(data []byte, e *toml.DecodeError) string {
	line, column := e.Position()
	var p unstable.Parser
	p.Reset(data)
	names := func(key unstable.Iterator) (out []string) {
		for key.Next() {
			out = append(out, string(key.Node().Data))
		}
		return out
	}
	var in func(table []string, x *unstable.Node) []string
	in = func(table []string, x *unstable.Node) []string {
		name := slices.Concat(table, names(x.Key()))
		first := x.Key()
		first.Next()
		if at := p.Shape(first.Node().Raw).Start; at.Line == line && at.Column == column {
			return name
		}
		if x.Value().Kind == unstable.InlineTable {
			for within := x.Value().Children(); within.Next(); {
				if found := in(name, within.Node()); found != nil {
					return found
				}
			}
		}
		return nil
	}
	var table []string
	for p.NextExpression() {
		switch x := p.Expression(); x.Kind {
		case unstable.Table, unstable.ArrayTable:
			table = names(x.Key())
		case unstable.KeyValue:
			if found := in(table, x); found != nil {
				return strings.Join(found, ".")
			}
		}
	}
	return strings.Join(e.Key(), ".")
}

// checkNames refuses a number or a table where a setting takes a name. go-toml only asks the
// type of the setting about text: a number goes straight into one that is an integer, whether
// that stands for anything or not, and a table into one that is a struct.
func checkNames(data []byte, v any) error {
	in, err := values(data)
	if err != nil {
		return err
	}
	return checkNamesOf(in, reflect.TypeOf(v).Elem(), "")
}

func checkNamesOf(in map[string]any, t reflect.Type, table string) error {
	if t.Kind() != reflect.Struct {
		return nil
	}
	for i := range t.NumField() {
		f := t.Field(i)
		name := f.Tag.Get("toml")
		for key, value := range in {
			if !strings.EqualFold(key, name) { // as go-toml finds the field
				continue
			}
			named, isName := reflect.New(f.Type).Interface().(encoding.TextUnmarshaler)
			_, isText := value.(string)
			sub, isTable := value.(map[string]any)
			var err error
			switch {
			case isName && isTable:
				err = fmt.Errorf("%s%s: it is written as text, and not as a table", table, name)
			case isName && !isText:
				if err = named.UnmarshalText(fmt.Append(nil, value)); err != nil {
					err = fmt.Errorf("%s%s: %w", table, name, err)
				}
			case isTable:
				err = checkNamesOf(sub, f.Type, table+name+".")
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

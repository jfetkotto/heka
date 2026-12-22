package config

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/jfetkotto/heka/internal/term"
)

//go:embed themes
var builtin embed.FS

// Theme gives the style of each scope, which is a name such as
// "ui.statusline" or "comment.line". Its files have the format of Helix.
type Theme struct {
	styles  map[string]term.Style
	colours map[string]term.Color // what its styles can use, by name
	palette []string              // the names of those that are its own
	rainbow []term.Style          // or nil
}

// Style returns the style of a scope, or else of the nearest scope that it is
// in: "comment.line" falls back on "comment".
func (t *Theme) Style(scope string) term.Style {
	s, _ := t.Find(scope)
	return s
}

// Find is Style, but also reports whether there is one.
func (t *Theme) Find(scope string) (term.Style, bool) {
	for {
		if s, ok := t.styles[scope]; ok {
			return s, true
		}
		i := strings.LastIndexByte(scope, '.')
		if i < 0 {
			return term.Style{}, false
		}
		scope = scope[:i]
	}
}

// Colour returns a colour by the name that the theme has for it in its palette, or by a scope
// that has it, such as "function". The scopes are the same in every theme.
func (t *Theme) Colour(name string) (term.Color, error) {
	if c, ok := t.colours[name]; ok {
		return c, nil
	}
	s, _ := t.Find(name)
	if c := cmp.Or(s.Fg, s.Bg); c != 0 {
		return c, nil
	}
	return 0, fmt.Errorf("the theme has no colour %q: use a scope such as \"function\" or \"comment\"%s", name, orOneOf(t.palette))
}

// Rainbow returns the styles for brackets by how deep they are, to begin anew after the last.
// Few themes say which, and the others have colours for code that are as different as they can
// be from each other.
func (t *Theme) Rainbow() []term.Style {
	if len(t.rainbow) > 0 {
		return t.rainbow
	}
	const enough = 6
	var out []term.Style
	text, _ := t.Find("ui.text")
	comment, _ := t.Find("comment")
	for _, scope := range []string{"keyword", "string", "function", "type", "constant", "constant.numeric", "special", "variable.parameter", "attribute", "tag", "label", "operator"} {
		s, _ := t.Find(scope)
		s = term.Style{Fg: s.Fg}
		if s.Fg != 0 && s.Fg != text.Fg && s.Fg != comment.Fg && !slices.Contains(out, s) && len(out) < enough {
			out = append(out, s)
		}
	}
	if len(out) < 3 { // the theme does without colours, but who asks for these wants them
		out = nil
		for _, n := range []uint8{3, 5, 6, 2, 4, 1} {
			out = append(out, term.Style{Fg: term.Palette(n)})
		}
	}
	return out
}

// Names returns what Colour takes: the colours of the theme's own palette, the scopes that have
// one, and those that every terminal has.
func (t *Theme) Names() (palette, scopes, terminal []string) {
	for _, name := range slices.Sorted(maps.Keys(t.styles)) {
		if s := t.styles[name]; cmp.Or(s.Fg, s.Bg) != 0 && t.colours[name] == 0 {
			scopes = append(scopes, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(namedColours)) {
		if namedColours[name] != 0 && !slices.Contains(t.palette, name) {
			terminal = append(terminal, name)
		}
	}
	return t.palette, scopes, terminal
}

func orOneOf(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return ", or one of its own: " + strings.Join(names, ", ")
}

const defaultTheme = "default"

// LoadTheme reads a theme from the themes directory in dir, or one that comes
// with heka.
func LoadTheme(dir, name string) (*Theme, error) {
	if name == "" {
		name = defaultTheme
	}
	raw, err := readTheme(dir, name, nil)
	if err != nil {
		return nil, err
	}
	colours, own := maps.Clone(namedColours), []string(nil)
	if p, ok := raw["palette"].(map[string]any); ok {
		for k, v := range p {
			s, _ := v.(string)
			c, err := parseColour(s, namedColours)
			if err != nil {
				return nil, fmt.Errorf("theme %s: palette.%s: %w", name, k, err)
			}
			colours[k] = c
			own = append(own, k)
		}
	}
	slices.Sort(own)
	t := &Theme{styles: map[string]term.Style{}, colours: colours, palette: own}
	for _, scope := range slices.Sorted(maps.Keys(raw)) {
		switch scope {
		case "palette", "inherits":
			continue
		case "rainbow":
			list, ok := raw[scope].([]any)
			if !ok {
				return nil, fmt.Errorf("theme %s: rainbow is a list of colours", name)
			}
			for _, v := range list {
				s, err := parseStyle(v, colours)
				if err != nil {
					return nil, fmt.Errorf("theme %s: rainbow: %w", name, err)
				}
				t.rainbow = append(t.rainbow, s)
			}
			continue
		}
		s, err := parseStyle(raw[scope], colours)
		if err != nil {
			return nil, fmt.Errorf("theme %s: %s: %w", name, scope, err)
		}
		t.styles[scope] = s
	}
	return t, nil
}

// readTheme reads the file of a theme with that of the one it inherits from
// under it. A scope replaces the inherited one whole, but a palette adds to
// the inherited palette.
func readTheme(dir, name string, seen []string) (map[string]any, error) {
	if n := len(seen); slices.Contains(seen[:max(n-1, 0)], name) {
		return nil, fmt.Errorf("theme %s inherits from itself", name)
	}
	if strings.ContainsAny(name, `/\`) {
		return nil, fmt.Errorf("%q is not the name of a theme", name)
	}
	// A user's theme that inherits from its own name means the one it hides.
	hidden := len(seen) > 0 && seen[len(seen)-1] == name
	data, err := themeFile(dir, name, hidden)
	if err != nil {
		return nil, err
	}
	raw := map[string]any{}
	if err := toml.Unmarshal(data, &raw); err != nil {
		var bad *toml.DecodeError
		if errors.As(err, &bad) {
			line, _ := bad.Position()
			return nil, fmt.Errorf("%s.toml:%d: %s", name, line, strings.TrimPrefix(bad.Error(), "toml: "))
		}
		return nil, fmt.Errorf("%s.toml: %w", name, err)
	}
	parent, ok := raw["inherits"].(string)
	if !ok {
		return raw, nil
	}
	base, err := readTheme(dir, parent, append(seen, name))
	if err != nil {
		return nil, err
	}
	palette := map[string]any{}
	for _, r := range []map[string]any{base, raw} {
		if p, ok := r["palette"].(map[string]any); ok {
			maps.Copy(palette, p)
		}
	}
	maps.Copy(base, raw)
	base["palette"] = palette
	return base, nil
}

// themeFile returns the file of a theme: the user's, unless hidden is set, or
// else the one that comes with heka.
func themeFile(dir, name string, hidden bool) ([]byte, error) {
	if dir != "" && !hidden {
		data, err := os.ReadFile(filepath.Join(dir, "themes", name+".toml"))
		if !errors.Is(err, fs.ErrNotExist) {
			return data, err
		}
	}
	if data, err := builtin.ReadFile("themes/" + name + ".toml"); err == nil {
		return data, nil
	}
	return nil, fmt.Errorf("there is no theme %s", name)
}

// Themes returns the names of all the themes there are, the user's included.
func Themes(dir string) []string {
	names := map[string]bool{}
	var files []fs.DirEntry
	if dir != "" {
		files, _ = os.ReadDir(filepath.Join(dir, "themes"))
	}
	ours, _ := builtin.ReadDir("themes")
	files = append(files, ours...)
	for _, e := range files {
		if name, ok := strings.CutSuffix(e.Name(), ".toml"); ok {
			names[name] = true
		}
	}
	return slices.Sorted(maps.Keys(names))
}

var namedColours = map[string]term.Color{
	"default": 0,
	"black":   term.Palette(0), "red": term.Palette(1), "green": term.Palette(2), "yellow": term.Palette(3),
	"blue": term.Palette(4), "magenta": term.Palette(5), "cyan": term.Palette(6), "light-gray": term.Palette(7),
	"gray": term.Palette(8), "light-red": term.Palette(9), "light-green": term.Palette(10), "light-yellow": term.Palette(11),
	"light-blue": term.Palette(12), "light-magenta": term.Palette(13), "light-cyan": term.Palette(14), "white": term.Palette(15),
}

func parseColour(s string, names map[string]term.Color) (term.Color, error) {
	if c, ok := names[s]; ok {
		return c, nil
	}
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if len(hex) > 6 {
			hex = hex[:6] // what follows is how opaque it is
		}
		if v, err := strconv.ParseUint(hex, 16, 32); err == nil && len(hex) == 6 {
			return term.RGB(uint8(v>>16), uint8(v>>8), uint8(v)), nil
		}
	} else if v, err := strconv.ParseUint(s, 10, 8); err == nil {
		return term.Palette(uint8(v)), nil
	}
	return 0, fmt.Errorf("%q is not a colour", s)
}

// parseStyle reads a style, which is either a foreground colour or a table.
// Keys it does not know are let by, as themes are written for other editors.
func parseStyle(v any, colours map[string]term.Color) (term.Style, error) {
	var s term.Style
	colour := func(v any, to *term.Color) error {
		name, _ := v.(string)
		c, err := parseColour(name, colours)
		*to = c
		return err
	}
	if _, ok := v.(string); ok {
		return s, colour(v, &s.Fg)
	}
	table, ok := v.(map[string]any)
	if !ok {
		return s, errors.New("a style is a colour or a table")
	}
	for key, to := range map[string]*term.Color{"fg": &s.Fg, "bg": &s.Bg} {
		if v, ok := table[key]; ok {
			if err := colour(v, to); err != nil {
				return s, err
			}
		}
	}
	mods, _ := table["modifiers"].([]any)
	for _, m := range mods {
		switch m {
		case "bold":
			s.Attrs |= term.Bold
		case "dim":
			s.Attrs |= term.Dim
		case "italic":
			s.Attrs |= term.Italic
		case "reversed":
			s.Attrs |= term.Reverse
		case "crossed_out":
			s.Attrs |= term.CrossedOut
		case "underlined":
			s.Underline = term.LineUnderline
		}
	}
	if u, ok := table["underline"].(map[string]any); ok {
		if v, ok := u["color"]; ok {
			if err := colour(v, &s.UnderlineColor); err != nil {
				return s, err
			}
		}
		s.Underline = term.LineUnderline
		switch u["style"] {
		case "curl":
			s.Underline = term.CurlUnderline
		case "dotted":
			s.Underline = term.DottedUnderline
		case "dashed":
			s.Underline = term.DashedUnderline
		case "double_line":
			s.Underline = term.DoubleUnderline
		}
	}
	return s, nil
}

package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/picker"
	"github.com/jfetkotto/heka/internal/snippet"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/tutorial"
)

// settings lets the editor open the config file and read it again.
type settings struct{ themes *themes }

// options returns what the editor has to know of the settings.
func (s settings) options(c config.Editor, l config.Languages, snippets []snippet.Entry) editor.Options {
	exclude, _ := picker.NewExclude(c.Exclude) // the config was checked when it was read
	words, _ := c.Todo()
	var todo editor.TodoWords
	for _, w := range words {
		todo = append(todo, w.Word)
	}
	return editor.Options{
		RestorePosition:  c.RestorePosition,
		PersistentUndo:   c.PersistentUndo,
		TextWidth:        c.TextWidth,
		AutoPairs:        c.AutoPairs,
		ContinueComments: c.ContinueComments,
		TrimWhitespace:   c.TrimWhitespace,
		AutoReload:       c.AutoReload,
		SoftWrap:         c.SoftWrap,
		ScrollOff:        &editor.ScrollOff{Lines: c.ScrollOff, Columns: c.HScrollOff},
		NoNumbers:        c.LineNumbers == config.NumbersOff,
		EditorConfig:     c.EditorConfig,
		ToggleWords:      c.ToggleWords,
		TodoWords:        todo,
		KeyHints:         c.KeyHints,

		SemanticHighlighting: c.SemanticHighlighting,
		InlayHints:           editor.InlayOptions(c.InlayHints),
		SearchHighlights:     c.SearchHighlights,
		SymbolHighlights:     c.SymbolHighlights,
		LinkedEditing:        c.LinkedEditing,
		ProjectMarkers:       c.ProjectMarkers,
		Exclude:              exclude,
		FollowSymlinks:       c.FollowSymlinks,
		ExplorerWidth:        c.ExplorerWidth,
		Icons:                c.HasIcons(),
		ExplorerKeys:         c.ExplorerKeys,
		NoVerticalLines:      !c.SplitLines.Vertical,
		HorizontalLines:      c.SplitLines.Horizontal,
		Folding: editor.FoldingOptions{
			Markers:     c.Folding.Markers,
			Marker:      [2]string(c.Folding.Marker),
			Syntax:      c.Folding.Syntax,
			Remember:    c.Folding.Remember,
			StartClosed: editor.StartClosed(c.Folding.StartClosed),
		},
		Git:            true,
		GitAliases:     c.Git.Aliases,
		PreviewBelow:   c.Picker.Preview == config.PreviewBelow,
		ColourPreviews: c.ColourPreviews.Show,
		Hex:            c.Xxd.Layout(),

		Tabs: map[config.ShowBufferline]editor.ShowTabs{
			config.BufferlineAlways:   editor.TabsAlways,
			config.BufferlineMultiple: editor.TabsMultiple,
		}[c.Bufferline.Show],
		Languages:  languages(l),
		Servers:    servers(l),
		Completion: editor.CompletionOptions(c.Completion),
		Snippets:   snippets,
		Themes:     s.themes,
		Tutorial:   openTutorial,
		Settings:   s,
	}
}

func openTutorial() (string, error) {
	dir, err := tutorial.Dir()
	if err != nil {
		return "", err
	}
	return tutorial.Write(dir, false)
}

// loadSnippets reads the snippets of the user. Their files have the names that
// VS Code has for languages, which are not all ours.
func loadSnippets(dir string) ([]snippet.Entry, error) {
	if dir == "" {
		return nil, nil
	}
	list, err := snippet.Load(filepath.Join(dir, "snippets"))
	for i, s := range list {
		if l := syntax.Lookup(s.Language); l != nil {
			list[i].Language = l.Name
		}
	}
	return list, err
}

// languages returns the settings for each language, by the name it has here.
func languages(l config.Languages) map[string]editor.LanguageOptions {
	out := map[string]editor.LanguageOptions{}
	for _, name := range slices.Sorted(maps.Keys(l.Language)) {
		out[syntax.Lookup(name).Name] = editor.LanguageOptions(l.Language[name])
	}
	return out
}

// servers returns the language servers to use, always in the same order.
func servers(l config.Languages) []lsp.Server {
	var out []lsp.Server
	for _, name := range slices.Sorted(maps.Keys(l.Server)) {
		s := l.Server[name]
		if !s.Enable {
			continue
		}
		langs := make([]string, len(s.Languages))
		for i, lang := range s.Languages {
			langs[i] = syntax.Lookup(lang).Name // it can be another name of it
		}
		out = append(out, lsp.Server{Name: name, Command: s.Command, Languages: langs, Roots: s.Roots, Settings: s.Settings, Optional: s.Known})
	}
	return out
}

var errNoPlace = errors.New("there is no place for settings: HOME is not set")

// Files returns the paths of config.toml and languages.toml. It makes neither, as reading the
// settings goes without them.
func (s settings) Files() ([]string, error) {
	if s.themes.dir == "" {
		return nil, errNoPlace
	}
	var out []string
	for _, name := range config.Files {
		out = append(out, filepath.Join(s.themes.dir, name))
	}
	return out, nil
}

// File returns the path of config.toml or languages.toml. If it is not there it
// is made first, for all the settings to be there to see.
func (s settings) File(part string) (string, error) {
	if s.themes.dir == "" {
		return "", errNoPlace
	}
	path := filepath.Join(s.themes.dir, part+".toml")
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return config.Setup(s.themes.dir, part+".toml")
	}
	return path, nil
}

// Reload reads the settings again, and the theme with them. If any has a
// mistake everything stays as it was.
func (s settings) Reload() (editor.Options, error) {
	cfg, err := config.Load(s.themes.dir)
	if err != nil {
		return editor.Options{}, err
	}
	langs, err := config.LoadLanguages(s.themes.dir)
	if err != nil {
		return editor.Options{}, err
	}
	snippets, err := loadSnippets(s.themes.dir)
	if err != nil {
		return editor.Options{}, err
	}
	if err := editor.CheckAliases(cfg.Editor.Git.Aliases); err != nil {
		return editor.Options{}, fmt.Errorf("config.toml: %w", err)
	}
	next := &themes{dir: s.themes.dir, editor: cfg.Editor}
	if err := next.Use(cfg.Theme); err != nil {
		return editor.Options{}, err
	}
	if next.wrong != nil {
		return editor.Options{}, fmt.Errorf("config.toml: %w", next.wrong)
	}
	if err := git.Trust(cfg.Editor.Git.TrustedRepositories); err != nil {
		return editor.Options{}, fmt.Errorf("config.toml: %w", err)
	}
	*s.themes = *next
	return s.options(cfg.Editor, langs, snippets), nil
}

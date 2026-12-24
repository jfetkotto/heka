// Package health says whether what heka needs is there, and how to get what is not.
package health

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/snippet"
	"github.com/jfetkotto/heka/internal/state"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/version"
)

// level is how well something is.
type level int

const (
	good  level = iota
	plain       // nothing to judge
	lack        // heka works without it
	bad         // to be put right
)

type report struct {
	w       io.Writer
	colours bool
	bad     int
}

func (r *report) style(code, s string) string {
	if !r.colours {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (r *report) title(s string) { fmt.Fprintf(r.w, "\n%s\n", r.style("1", s)) }

// say writes a line about something, and below it what to do.
func (r *report) say(l level, about, what string, hints ...string) {
	mark := map[level]string{good: r.style("32", "✓"), plain: " ", lack: r.style("33", "!"), bad: r.style("31", "✗")}[l]
	if l == bad {
		r.bad++
	}
	// The git config of a repository can say what a tool is, and it is not to do more than show.
	fmt.Fprintf(r.w, "  %s %-14s %s\n", mark, term.Harmless(about), term.Harmless(what))
	for _, h := range hints {
		fmt.Fprintf(r.w, "    %-14s %s\n", "", r.style("2", term.Harmless(h)))
	}
}

// Report writes what works here and what does not: for everything, or for a language or
// file. The error is for what has to be put right.
func Report(w io.Writer, about string) error {
	r := &report{w: w}
	if f, ok := w.(*os.File); ok {
		r.colours = os.Getenv("NO_COLOR") == "" && term.IsTerminal(f)
	}
	dir, err := config.Dir()
	cfg, langs := config.Default(), config.DefaultLanguages()
	if err == nil {
		cfg, _ = config.Load(dir) // settings says what is wrong
		langs, _ = config.LoadLanguages(dir)
	}
	if about != "" {
		l, err := find(about)
		if err != nil {
			return err
		}
		r.language(l, langs, about)
	} else {
		fmt.Fprintf(w, "heka %s, %s/%s\n", version.String(), runtime.GOOS, runtime.GOARCH)
		r.settings(dir, err, cfg)
		r.terminal(cfg.Editor)
		r.tools()
		r.servers(langs)
	}
	switch r.bad {
	case 0:
		return nil
	case 1:
		return errors.New("one thing is to be put right")
	}
	return fmt.Errorf("%d things are to be put right", r.bad)
}

func (r *report) settings(dir string, err error, cfg config.Config) {
	r.title("Settings")
	if err != nil {
		r.say(bad, "directory", err.Error())
	} else {
		for _, file := range config.Files {
			r.file(dir, file)
		}
		if err := editor.CheckAliases(cfg.Editor.Git.Aliases); err != nil {
			r.say(bad, "aliases", err.Error())
		}
		if err := git.Trust(cfg.Editor.Git.TrustedRepositories); err != nil {
			r.say(bad, "git", strings.ReplaceAll(err.Error(), "\n", "; "))
		}
		if cfg.Theme == "" {
			r.say(bad, "theme", "none is set", ":theme shows those that there are")
		} else if t, err := config.LoadTheme(dir, cfg.Theme); err != nil {
			r.say(bad, "theme", err.Error(), ":theme shows those that there are")
		} else if err := cfg.Editor.CheckTheme(t); err != nil {
			r.say(bad, "theme", err.Error())
		} else {
			r.say(good, "theme", cfg.Theme)
		}
		list, err := snippet.Load(filepath.Join(dir, "snippets"))
		if err != nil {
			r.say(bad, "snippets", strings.ReplaceAll(err.Error(), "\n", "; "))
		} else if len(list) > 0 {
			r.say(good, "snippets", fmt.Sprint(len(list)))
		} else {
			r.say(plain, "snippets", "none in "+short(filepath.Join(dir, "snippets")))
		}
	}
	if dir, err := state.DefaultDir(); err != nil {
		r.say(bad, "state", err.Error())
	} else if err := writable(dir); err != nil {
		r.say(bad, "state", err.Error(), "undo, positions, marks and unsaved changes are kept there")
	} else {
		r.say(good, "state", short(dir))
	}
}

// file says how one with settings is.
func (r *report) file(dir, file string) {
	u, err := config.Check(dir, file)
	switch {
	case err != nil:
		r.say(bad, file, strings.TrimPrefix(err.Error(), file+":"), "heka uses the defaults for all of it until this is put right")
		return
	case u.Created:
		if to, err := os.Readlink(u.Path); err == nil {
			r.say(bad, file, short(u.Path)+" is a link to "+to+", which is not there", "heka uses the defaults for all of it until this is put right")
			return
		}
		r.say(plain, file, "not there, so the defaults are used", "heka setup writes it")
		return
	}
	var wrong []string
	for _, n := range u.Unknown {
		wrong = append(wrong, fmt.Sprintf("line %d: there is no setting %s", n.Line, n.Name))
	}
	if u.Invalid != nil {
		wrong = append(wrong, strings.TrimSpace(u.Invalid.Error()))
	}
	if len(wrong) > 0 {
		r.say(bad, file, short(u.Path), append(wrong, "heka uses the defaults for all of it until this is put right")...)
		return
	}
	var hints []string
	if n := len(u.Added); n > 0 {
		hints = append(hints, fmt.Sprintf("without %d of the settings, which have their defaults: heka setup update adds them", n))
	}
	if len(u.NotAdded) > 0 {
		hints = append(hints, "to be added by hand, as their table is not written as [table]: "+strings.Join(u.NotAdded, ", "))
	}
	r.say(good, file, short(u.Path), hints...)
}

// writable returns why files cannot be made in a directory, or in the one that it would
// be made in. It makes nothing that stays.
func writable(dir string) error {
	for {
		info, err := os.Stat(dir)
		if errors.Is(err, os.ErrNotExist) && dir != filepath.Dir(dir) {
			dir = filepath.Dir(dir)
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", dir)
		}
		break
	}
	f, err := os.CreateTemp(dir, ".heka-health-*")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}

func (r *report) terminal(c config.Editor) {
	r.title("Terminal")
	f, ok := r.w.(*os.File)
	if !ok || !term.IsTerminal(f) {
		r.say(plain, "", "this does not go to a terminal, so there is nothing to say of one")
		return
	}
	name := "TERM is " + os.Getenv("TERM")
	if p := os.Getenv("TERM_PROGRAM"); p != "" && p != "tmux" {
		name = strings.TrimSpace(p+" "+os.Getenv("TERM_PROGRAM_VERSION")) + ", " + name
	}
	if w, h, err := term.Size(f); err == nil {
		name += fmt.Sprintf(", %d by %d", w, h)
	}
	r.say(good, "name", name)
	inTmux := os.Getenv("TMUX") != ""
	if inTmux {
		out, err := said("tmux", "-V")
		if err != nil {
			r.say(lack, "tmux", "it does not say its version: "+err.Error())
		} else {
			r.say(good, "tmux", strings.TrimPrefix(out, "tmux "))
		}
	}
	switch n := term.Colours(f); {
	case n == 1<<24:
		r.say(good, "colours", "all")
	case inTmux:
		r.say(lack, "colours", fmt.Sprintf("%d, so themes are only close to what they should be", n),
			"if the terminal around tmux has them all, put this in ~/.tmux.conf and start tmux",
			"anew, with what TERM is outside of it in place of xterm-256color:",
			"set -ga terminal-overrides ',xterm-256color:Tc'")
	case n == 0:
		r.say(lack, "colours", "none", "NO_COLOR is set, or TERM is not right")
	default:
		r.say(lack, "colours", fmt.Sprintf("%d, so themes are only close to what they should be", n), "if the terminal has them all, set COLORTERM=truecolor")
	}
	if a, err := term.Ask(); err != nil {
		r.say(plain, "keys", "not asked: "+err.Error())
	} else {
		switch {
		case a.Keyboard:
			r.say(good, "keys", "it tells them all apart")
		case a.Answered:
			r.say(plain, "keys", "it sends some alike, such as tab and ctrl-i")
		default:
			r.say(lack, "keys", "the terminal did not answer")
		}
		if a.Images {
			r.say(good, "images", "yes, so the logo is one")
		} else {
			r.say(plain, "images", "no, so the logo is drawn with blocks")
		}
	}
	if tool := term.ClipboardTool(); tool != "" {
		r.say(good, "clipboard", "with "+tool)
	} else {
		hints := []string{"paste with the keys of the terminal"}
		if inTmux {
			hints = append(hints, "for copying tmux needs: set -g set-clipboard on")
		}
		if os.Getenv("SSH_CONNECTION") == "" && os.Getenv("SSH_TTY") == "" {
			hints = append(hints, "or install wl-clipboard, xclip or xsel")
		}
		r.say(lack, "clipboard", "only to copy, by asking the terminal", hints...)
	}
	r.font(c)
}

// font draws what shows whether the font has the symbols and the lines are as high as it.
func (r *report) font(c config.Editor) {
	sep := c.Statusline.SectionSeparators
	fmt.Fprintf(r.w, "\n    %s%s  %s  %s\n", r.style("30;44", " one "), r.style("34", sep.Left), r.style("34", sep.Right)+r.style("30;44", " two "), r.style("34", "████"))
	fmt.Fprintf(r.w, "    %s%s  %s  %s\n\n", r.style("30;44", " one "), r.style("34", sep.Left), r.style("34", sep.Right)+r.style("30;44", " two "), r.style("34", "████"))
	var symbols []string
	for _, s := range []string{c.Git.BranchSymbol, c.Diagnostics.Error, c.Diagnostics.Warning, c.Diagnostics.Info, c.Diagnostics.Hint, c.Folding.Symbol, c.Git.Added, c.Git.Changed, c.Git.Deleted} {
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(symbols, s) {
			symbols = append(symbols, s)
		}
	}
	fmt.Fprintf(r.w, "    %s\n\n", strings.Join(symbols, "  "))
	for _, s := range []string{
		"Gaps between the rows, or steps beside the blocks: the terminal has more line spacing",
		"than the font is made for. Lower it, to about 0.82 for Fira Code in Terminal.app.",
		"Boxes or question marks: the font does not have the symbols. Use a Nerd Font, or",
		"section-separators = \"block\" or \"none\", and a branch-symbol of your own.",
	} {
		fmt.Fprintf(r.w, "    %s\n", r.style("2", s))
	}
}

func (r *report) tools() {
	r.title("Programs")
	if v, err := said("git", "--version"); err != nil {
		r.say(lack, "git", "not found, so there are no changes, blame, history or :git")
	} else {
		r.say(good, "git", strings.TrimPrefix(v, "git version "))
		r.gitTools()
	}
	if v, err := said("rg", "--version"); err != nil {
		r.say(lack, "ripgrep", "not found: searching a project works without it, but is slower")
	} else {
		r.say(good, "ripgrep", strings.TrimPrefix(v, "ripgrep "))
	}
}

// gitTools says whether git starts heka to compare files and to solve conflicts, and what
// its config needs for that. It is the user's, so heka does not write to it.
func (r *report) gitTools() {
	for _, x := range []struct {
		name, does string
		lines      []string
	}{
		{"diff", "git difftool", []string{`[diff]`, `    tool = heka`, `[difftool "heka"]`, `    cmd = heka diff \"$LOCAL\" \"$REMOTE\"`}},
		{"merge", "git mergetool", []string{`[merge]`, `    tool = heka`, `[mergetool "heka"]`, `    cmd = heka merge \"$BASE\" \"$LOCAL\" \"$REMOTE\" \"$MERGED\"`, `    trustExitCode = true`}},
	} {
		get := func(key string) string {
			s, _ := said("git", "config", "--get", key) // an error is that it is not set
			return s
		}
		tool := get(x.name + ".tool")
		if tool != "" && strings.Contains(get(x.name+"tool."+tool+".cmd"), "heka "+x.name) {
			r.say(good, x.name+"tool", x.does+" starts heka")
			continue
		}
		what := x.does + " does not start heka"
		if tool != "" && tool != "heka" {
			what = x.does + " starts " + tool
		}
		r.say(plain, x.name+"tool", what+". For heka, git config --global --edit and add:", x.lines...)
	}
}

// said returns the first line of what a program says.
func said(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = time.Second // for one that it has started and that keeps its output open
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // it has ended itself
	}
	line, _, _ := strings.Cut(string(out), "\n")
	return strings.TrimSpace(line), err
}

func (r *report) servers(l config.Languages) {
	r.title("Language servers")
	others := 0
	for _, name := range slices.Sorted(maps.Keys(l.Server)) {
		s := l.Server[name]
		if _, err := exec.LookPath(s.Command[0]); s.Known && err != nil {
			others++
			continue
		}
		r.server(name, s)
	}
	if others > 0 {
		r.say(plain, "", fmt.Sprintf("%d others that heka knows are not installed", others))
	}
	for _, name := range slices.Sorted(maps.Keys(l.Language)) {
		if f := l.Language[name].Formatter; len(f) > 0 {
			r.program(name, f[0], "formats "+name)
		}
	}
	fmt.Fprintf(r.w, "\n    %s\n", r.style("2", "heka health and the name of a language or file says more about that"))
}

func (r *report) server(name string, s config.Server) {
	about := "for " + strings.Join(s.Languages, ", ")
	if !s.Enable {
		r.say(plain, name, "turned off, "+about)
		return
	}
	r.program(name, s.Command[0], about)
}

// start runs a server to see whether it answers, as a program can be there and not work.
func (r *report) start(name string, s config.Server, root string) {
	if _, err := exec.LookPath(s.Command[0]); err != nil {
		return
	}
	const enough = 20 * time.Second
	ready, exited := make(chan struct{}, 1), make(chan error, 1)
	began := time.Now()
	c, err := lsp.Start(lsp.Server{Name: name, Command: s.Command, Settings: s.Settings}, root, new(lsp.Log), lsp.Events{
		Ready:      func() { ready <- struct{}{} },
		Exited:     func(err error) { exited <- err },
		Notified:   func(string, json.RawMessage) {},
		Asked:      func(_ string, _ json.RawMessage, reply func(any)) { reply(nil) },
		Registered: func(bool) {},
	})
	if err != nil {
		r.say(bad, "", "it does not start: "+err.Error())
		return
	}
	select {
	case <-ready:
		r.say(good, "", fmt.Sprintf("it answers after %s, in %s", time.Since(began).Round(10*time.Millisecond), short(root)))
	case err := <-exited:
		r.say(bad, "", fmt.Sprintf("it ends before it answers: %v", err), strings.Join(s.Command, " ")+" may say why")
		return
	case <-time.After(enough):
		r.say(bad, "", fmt.Sprintf("it does not answer in %s", enough))
	}
	c.Stop(2 * time.Second)
}

// program says where one is.
func (r *report) program(about, name, what string) {
	path, err := exec.LookPath(name)
	switch {
	case errors.Is(err, exec.ErrNotFound):
		r.say(lack, about, what+": "+name+" is not installed, or not in PATH")
	case err != nil:
		r.say(lack, about, what+": "+err.Error())
	default:
		r.say(good, about, what+": "+short(path))
	}
}

// find returns the language with a name, or that of a file. That can go by the directories that a
// file is in too, whether they were typed or not.
func find(about string) (*syntax.Language, error) {
	if l := syntax.Lookup(about); l != nil {
		return l, nil
	}
	path, err := filepath.Abs(about)
	if err != nil {
		return nil, err
	}
	first := ""
	// To open a pipe waits for who writes to it.
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		if f, err := os.Open(path); err == nil {
			first, _ = bufio.NewReader(io.LimitReader(f, 1000)).ReadString('\n')
			f.Close()
		}
	}
	if l := syntax.Detect(filepath.ToSlash(path), strings.TrimSpace(first)); l != nil {
		return l, nil
	}
	return nil, fmt.Errorf("there is no language %s, and no language for a file of that name", about)
}

func (r *report) language(l *syntax.Language, c config.Languages, about string) {
	fmt.Fprintln(r.w, r.style("1", l.Name))
	has, err := l.Support()
	if err != nil {
		r.say(bad, "grammar", err.Error())
	}
	for _, p := range []struct {
		name, what string
		has        bool
	}{
		{"colours", "by its syntax", has.Highlights},
		{"objects", "functions, classes and the like can be selected and gone to", has.Objects},
		{"folding", "by its syntax", has.Folds},
		{"indentation", "by what the lines say", has.Indents},
	} {
		if p.has {
			r.say(good, p.name, p.what)
		} else {
			r.say(plain, p.name, "nothing of its own")
		}
	}

	file := about
	if syntax.Lookup(about) != nil {
		file = "file"
	}
	file, _ = filepath.Abs(file)
	is := func(name string) bool { return syntax.Lookup(name) == l }
	found := false
	for _, name := range slices.Sorted(maps.Keys(c.Server)) {
		s := c.Server[name]
		if !slices.ContainsFunc(s.Languages, is) {
			continue
		}
		found = true
		r.server(name, s)
		if s.Enable {
			r.start(name, s, lsp.Server{Roots: s.Roots}.Root(file))
		}
	}
	if !found {
		r.say(plain, "server", "none is set in languages.toml")
	}
	for _, name := range slices.Sorted(maps.Keys(c.Language)) {
		o := c.Language[name]
		if !is(name) {
			continue
		}
		if len(o.Formatter) > 0 {
			r.program("formatter", o.Formatter[0], strings.Join(o.Formatter, " "))
		}
		if o.FormatOnSave {
			r.say(good, "on saving", "it is formatted")
		}
	}
}

// short returns a path as one types it.
func short(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~/" + rest
	}
	return path
}

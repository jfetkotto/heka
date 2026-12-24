package editor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

// gitRun is a command that git was given, which can be waiting for others.
type gitRun struct {
	what string
	stop context.CancelFunc
}

// typedGit runs git as it was typed, or shows what the editor has for it. With terminal
// set git gets that, to ask questions or to open an editor in.
func (e *Editor) typedGit(line string, terminal bool) error {
	args, err := splitArgs(line)
	if err != nil {
		return err
	}
	if terminal {
		return e.gitInTerminal(args)
	}
	if len(args) == 0 {
		args = []string{"status"}
	}
	if len(args) == 1 {
		switch args[0] {
		case "status":
			e.pickChange()
			return nil
		case "commit":
			e.startCommit()
			return nil
		case "blame":
			return e.blame()
		}
	}
	if args, err = e.withFile(args); err != nil {
		return err
	}

	ctx, stop := context.WithCancel(context.Background())
	r := &gitRun{what: "git " + args[0], stop: stop}
	e.gitRuns = append(e.gitRuns, r)
	e.say("%s…", r.what)
	here, dir, columns := workingDir(), e.gitDir(), max(e.view.width, 40)
	before, done, messages := e.gitLast, make(chan struct{}), e.messages
	e.gitLast = done
	worker.Go(func() {
		defer stop()
		if before != nil {
			<-before
		}
		m := gitRan{run: r, args: args}
		if m.err = ctx.Err(); m.err == nil {
			m.said, m.err = git.Command(ctx, git.Where(ctx, here, dir), columns, args...)
		} else {
			m.err = errors.New("stopped")
		}
		close(done)
		messages <- m
	})
	return nil
}

var aliasName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// CheckAliases returns an error for a name that cannot stand for a git command.
func CheckAliases(aliases map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(aliases)) {
		if !aliasName.MatchString(name) {
			return fmt.Errorf("editor.git.aliases: %q cannot be a command", name)
		}
		if aliases[name] != "" && isTyped(name) {
			return fmt.Errorf("editor.git.aliases.%s: there is a command :%s already", name, name)
		}
		if _, err := splitArgs(aliases[name]); err != nil {
			return fmt.Errorf("editor.git.aliases.%s: %w", name, err)
		}
	}
	return nil
}

// isTyped reports whether there is a command with a name.
func isTyped(name string) bool {
	return slices.ContainsFunc(typedCommands, func(c typedCommand) bool { return slices.Contains(c.names, name) })
}

// aliasesFrom returns the aliases that start with what was typed. There are too many of
// them to show before anything is.
func (e *Editor) aliasesFrom(typed string) (out []string) {
	for _, name := range slices.Sorted(maps.Keys(e.options.GitAliases)) {
		if typed != "" && strings.HasPrefix(name, typed) && e.options.GitAliases[name] != "" && !isTyped(name) {
			out = append(out, name)
		}
	}
	return out
}

// aboutTyped returns what a command stands for if it is an alias.
func (e *Editor) aboutTyped(name string) string {
	if alias := e.options.GitAliases[name]; alias != "" && !isTyped(name) {
		return "git " + alias
	}
	return ""
}

// TerminalRun is a command that is to have the terminal for itself.
type TerminalRun struct {
	Cmd  *exec.Cmd
	what string
}

func (e *Editor) gitInTerminal(args []string) error {
	if len(args) == 0 {
		return errors.New("what is git to do? As in :git! rebase -i main")
	}
	if len(e.gitRuns) > 0 || e.committing > 0 || e.toTerminal {
		return errors.New("git is still busy: :git-stop stops it")
	}
	args, err := e.withFile(args)
	if err != nil {
		return err
	}
	e.toTerminal = true
	here, dir, messages, by := workingDir(), e.gitDir(), e.messages, time.Now().Add(busyLimit)
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		messages <- forTerminal{&TerminalRun{git.InTerminal(git.Where(ctx, here, dir), args...), "git " + args[0]}, by}
	})
	return nil
}

// forTerminal is a git command that is to have the terminal. It has to wait until git has done
// what it was given before, also by keys that came after it.
type forTerminal struct {
	run *TerminalRun
	by  time.Time // when that is to be
}

func (m forTerminal) apply(e *Editor) {
	left := time.Until(m.by)
	e.toTerminal = false
	switch {
	case !e.gitBusy():
		e.terminalRun = m.run
	case left <= 0:
		e.fail(errors.New("git is still busy"))
	default:
		e.toTerminal = true
		last, messages := e.gitLast, e.messages
		worker.Go(func() {
			waitGit(last, left)
			messages <- m
		})
	}
}

// TakeTerminalRun returns, once, the command that is to have the terminal, or nil. RanIn
// is to be called after it.
func (e *Editor) TakeTerminalRun() *TerminalRun {
	r := e.terminalRun
	e.terminalRun = nil
	return r
}

// RanIn takes in what a command in the terminal did.
func (e *Editor) RanIn(r *TerminalRun, err error) {
	kept := e.reloadChanged()
	e.outdateGit("")
	switch {
	case err != nil:
		e.fail(fmt.Errorf("%s failed: %w", r.what, err))
	case len(kept) > 0:
		e.fail(notRead(kept))
	default:
		e.say("%s: done", r.what)
	}
	e.settle()
}

func notRead(kept []string) error {
	return fmt.Errorf("not read again, as there are changes that are not written: %s", strings.Join(kept, ", "))
}

// withFile puts the path of the file in view in the place of each %.
func (e *Editor) withFile(args []string) ([]string, error) {
	args = slices.Clone(args)
	for i, a := range args {
		if a != "%" {
			continue
		}
		if e.view.doc.path == "" {
			return nil, errNoFile
		}
		args[i] = e.view.doc.path
	}
	return args, nil
}

// splitArgs splits a line at spaces, but for those in quotes or after a backslash.
func splitArgs(line string) (args []string, err error) {
	var arg strings.Builder
	in, quote, escaped := false, rune(0), false
	for _, c := range line {
		switch {
		case escaped:
			if quote == '"' && c != '"' && c != '\\' {
				arg.WriteByte('\\')
			}
			arg.WriteRune(c)
			escaped = false
		case c == '\\' && quote != '\'':
			in, escaped = true, true
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				arg.WriteRune(c)
			}
		case c == '\'' || c == '"':
			in, quote = true, c
		case c == ' ' || c == '\t':
			if in {
				args = append(args, arg.String())
				arg.Reset()
			}
			in = false
		default:
			in = true
			arg.WriteRune(c)
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("there is no second %c", quote)
	}
	if escaped {
		arg.WriteByte('\\')
	}
	if in {
		args = append(args, arg.String())
	}
	return args, nil
}

type gitRan struct {
	run  *gitRun
	args []string
	said string
	err  error
}

func (m gitRan) apply(e *Editor) {
	e.gitRuns = slices.DeleteFunc(e.gitRuns, func(r *gitRun) bool { return r == m.run })
	kept := e.reloadChanged()
	e.outdateGit("")
	if p := e.picker; p != nil && p.changes != nil {
		e.listChanges(p.changes)
	}
	said := strings.Trim(m.said, "\n")
	one := !strings.Contains(said, "\n")
	if !one && !strings.Contains(said, git.WantsEditor) { // or there is nothing more to it
		e.showSaid(m.run.what, m.args, strings.TrimLeft(m.said, "\n"))
	}
	switch {
	case m.err != nil && git.WantsTerminal(said):
		e.fail(fmt.Errorf("%s needs the terminal: use :git! in place of :git", m.run.what))
	case m.err != nil && one && said != "":
		e.fail(errors.New(strings.TrimPrefix(strings.TrimPrefix(said, "fatal: "), "error: ")))
	case m.err != nil:
		e.fail(fmt.Errorf("%s failed: %w", m.run.what, m.err))
	case len(kept) > 0:
		e.fail(notRead(kept))
	case one && said != "":
		e.say("%s", said)
	default:
		e.say("%s: done", m.run.what)
	}
	e.settle()
}

// showSaid shows what git said in a view of its own, or in the one that has what it said
// before. The keys go there, unless the user is in the middle of something.
func (e *Editor) showSaid(what string, args []string, said string) {
	name := ""
	if slices.Contains([]string{"diff", "show", "log", "stash"}, args[0]) && strings.Contains("\n"+said, "\ndiff --") {
		name = "x.diff"
	}
	e.showBelow(fixedDocument("["+what+"]", name, said))
}

// showBelow shows a text that is no file as showSaid does, of which there is only one.
func (e *Editor) showBelow(d *Document) {
	d.output = true
	from, mode := e.view, e.mode
	busy := mode != Normal || e.picker != nil || e.prompt != nil || e.node != nil || e.onChar != nil
	i := slices.IndexFunc(e.views, func(v *View) bool { return v.doc.output })
	e.docs = append(e.docs, d)
	if i >= 0 {
		e.showIn(e.views[i], d)
		if !busy {
			e.focus(e.views[i])
		}
	} else if err := e.splitView(false); err == nil {
		e.showIn(e.view, d)
	} else if busy {
		e.docs = e.docs[:len(e.docs)-1] // there is no room, and no moment to make some
		return
	} else {
		e.show(d)
	}
	if busy {
		e.view, e.mode = from, mode
	}
	for _, old := range slices.Clone(e.docs) {
		if old.output && old != d {
			last := e.last
			e.close(old)
			if last != old {
				e.last = last
			}
		}
	}
}

// closeSaid closes what git said, with its view if there are others.
func (e *Editor) closeSaid() {
	d := e.view.doc
	if len(e.fileViews()) > 1 {
		e.removeView(e.view)
	}
	e.close(d)
}

// reloadChanged reads the files again that are not on disk as they were, each as a change
// that can be undone. It returns those that it did not as they have unsaved changes.
func (e *Editor) reloadChanged() (kept []string) {
	for _, d := range e.docs {
		if d.path == "" || d.commit != nil || !d.disk.exists {
			continue
		}
		info, err := os.Stat(d.path)
		if err != nil || stateOf(info) == d.disk {
			continue // one that is gone stays, to be written again
		}
		if d.Modified() {
			kept = append(kept, d.Name())
		} else if fresh, err := openDocument(d.path); err == nil {
			e.fail(e.replaceText(d, fresh))
		}
	}
	return kept
}

// replaceText has a document take the text of one that was just read.
func (e *Editor) replaceText(d, fresh *Document) error {
	if d.hex != nil {
		return e.replaceBytes(d, fresh)
	}
	if c, err := edit.NewChangeSet(d.text.Len(), lineChanges(d.text, fresh.text)...); err == nil && !c.Empty() {
		// A cursor in lines that are replaced would end up after them, so it goes to the
		// same place in what they became.
		old, at := d.text, map[*View]int{}
		for _, v := range e.views {
			if v.doc != d {
				continue
			}
			from := v.sel.Primary().Cursor(old)
			for change := range c.Changes() {
				if from >= change.From && from < change.To {
					at[v] = placeIn(old, fresh.text, from, change.From, c.MapPos(change.From, edit.Before), len(change.Text), d.TabWidth())
				}
			}
		}
		e.changeWhole(d, c)
		if !fresh.encoding.Same(d.encoding) {
			d.switches = append(slices.Clip(d.switches), encodingSwitch{d.history.At(), d.encoding, fresh.encoding})
		}
		for v, to := range at {
			e.setSelection(v, edit.Select(0, edit.Point(to)))
		}
	}
	d.disk, d.eol, d.mixed, d.indent = fresh.disk, fresh.eol, fresh.mixed, fresh.indent
	d.findIndent()
	d.diskSum = fresh.diskSum
	d.encoding, d.encoded = fresh.encoding, fresh.encoded
	d.history.MarkSaved()
	return nil
}

// placeIn returns what is as many lines below the start of a change, and as far along the
// line, as a place was before. The change has n bytes now.
func placeIn(old, now text.Rope, place, start, startNow, n, tab int) int {
	last := now.Line(startNow)
	if n > 0 {
		last = now.Line(startNow + n - 1)
	}
	line := min(now.Line(startNow)+old.Line(place)-old.Line(start), last)
	return atColumn(now, line, Column(old, place, tab), tab)
}

// follower returns what finds a place of one text in another, by the lines that are not the
// same. A place in one of those stays as far along in what it became.
func follower(old, now text.Rope, tab int) func(at int) int {
	type changed struct {
		edit.Change
		now int
	}
	var all []changed
	c, err := edit.NewChangeSet(old.Len(), lineChanges(old, now)...)
	if err != nil {
		return func(at int) int { return min(at, now.Len()) } // it cannot be
	}
	for x, at := range c.Changes() {
		all = append(all, changed{x, at})
	}
	return func(at int) int {
		i := sort.Search(len(all), func(i int) bool { return all[i].To > at })
		if i < len(all) && all[i].From <= at {
			return placeIn(old, now, at, all[i].From, all[i].now, len(all[i].Text), tab)
		}
		return c.MapPos(at, edit.After)
	}
}

// lineChanges returns the changes from one text to another by whole lines, so that what
// is between them stays in place.
func lineChanges(old, fresh text.Rope) (out []edit.Change) {
	a, b := diff.Lines(old.String()), diff.Lines(fresh.String())
	for _, h := range diff.Hunks(a, b) {
		out = append(out, edit.Change{From: lineOffset(old, h.A), To: lineOffset(old, h.AEnd), Text: strings.Join(b[h.B:h.BEnd], "")})
	}
	return out
}

// stopGit stops the command that git is busy with.
func (e *Editor) stopGit() error {
	if len(e.gitRuns) == 0 {
		return errors.New("git is not running")
	}
	e.gitRuns[0].stop()
	return nil
}

// gitWords are what to complete a command for git with, once they are there.
type gitWords struct {
	git.Words
	asked, known bool
	listed       string // the directory that names has
	names        []string
}

// completeGit returns what the last word of a line for git could go on as. before are
// words that go before those in the line.
func (e *Editor) completeGit(w *gitWords, before []string, line string) (from int, items []string) {
	if !w.asked {
		w.asked = true
		here, dir, messages, p := workingDir(), e.gitDir(), e.messages, e.prompt
		worker.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
			defer cancel()
			messages <- gitWordsFound{w, p, git.FindWords(ctx, here, dir)}
		})
	}
	if !w.known {
		return 0, nil
	}
	from = lastWord(line)
	args, err := splitArgs(line[:from])
	if err != nil {
		return 0, nil
	}
	args = append(slices.Clone(before), args...)
	last := line[from:]
	if strings.HasPrefix(last, "-") {
		return from, nil
	}
	if len(args) == 0 {
		return from, matching(w.Commands, last)
	}

	plain := 0 // how many there are already that are no flags
	for _, a := range args[1:] {
		if !strings.HasPrefix(a, "-") {
			plain++
		}
	}
	var refs []string
	files := false
	switch args[0] {
	case "switch", "merge", "rebase", "cherry-pick", "branch", "revert", "tag", "worktree":
		refs = slices.Concat(w.Branches, w.Remote, w.Tags)
		if args[0] == "switch" {
			refs = slices.Concat(w.Branches, w.unmatched())
		}
	case "checkout":
		refs, files = slices.Concat(w.Branches, w.unmatched(), w.Remote, w.Tags), true
	case "log", "diff", "show", "reset", "restore", "blame", "difftool":
		refs, files = slices.Concat(w.Branches, w.Remote, w.Tags), true
		if args[0] == "restore" {
			refs = nil
		}
	case "push", "pull", "fetch":
		refs = w.Remotes
		if plain > 0 {
			refs = slices.Concat(w.Branches, w.Tags)
		}
	case "stash":
		if plain == 0 {
			refs = []string{"apply", "branch", "clear", "drop", "list", "pop", "push", "show"}
		}
	case "remote":
		refs = []string{"add", "get-url", "prune", "remove", "rename", "set-url", "show", "update"}
		if plain > 0 {
			refs = w.Remotes
		}
	default:
		files = true
	}
	if slices.Contains(args, "--") {
		refs, files = nil, true
	}
	items = matching(refs, last)
	if files {
		items = append(items, w.files(last)...)
	}
	return from, items
}

// unmatched returns the branches of remotes that there is none here for, by the name that
// one would get.
func (w *gitWords) unmatched() (out []string) {
	for _, r := range w.Remote {
		for _, remote := range w.Remotes {
			if name, ok := strings.CutPrefix(r, remote+"/"); ok && !slices.Contains(w.Branches, name) && !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out
}

// files returns the paths that a word could go on as, quoted if they have to be.
func (w *gitWords) files(word string) (out []string) {
	typed := word
	if args, err := splitArgs(word); err == nil && len(args) == 1 {
		typed = args[0]
	} else if args, err := splitArgs(word + word[:min(1, len(word))]); err == nil && len(args) == 1 {
		typed = args[0] // the second quote is still to come
	}
	at := strings.LastIndexByte(typed, '/') + 1
	dir := typed[:at]
	full := dir
	if !filepath.IsAbs(dir) {
		full = filepath.Join(w.Dir, dir)
	}
	if full != w.listed {
		w.listed = full
		w.names, _ = list(full) // there is nothing to go on with if it fails
	}
	for _, n := range matching(w.names, typed[at:]) {
		if n == ".git/" || strings.HasPrefix(n, ".") && !strings.HasPrefix(typed[at:], ".") {
			continue
		}
		out = append(out, quoted(dir+n))
	}
	return out
}

// quoted returns a word as splitArgs takes it for one.
func quoted(s string) string {
	if !strings.ContainsAny(s, " \t'\"\\") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// lastWord returns where the last word of a line begins, which can be in quotes.
func lastWord(line string) int {
	from, quote, escaped := 0, rune(0), false
	for i, c := range line {
		switch {
		case escaped:
			escaped = false
		case c == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == ' ' || c == '\t':
			from = i + 1
		}
	}
	return from
}

type gitWordsFound struct {
	w     *gitWords
	p     *Prompt
	words git.Words
}

func (m gitWordsFound) apply(e *Editor) {
	m.w.Words, m.w.known = m.words, true
	if p := m.p; e.prompt == p && p != nil && p.chosen == 0 {
		p.refresh()
	}
}

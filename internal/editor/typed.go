package editor

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/disk"
	"github.com/jfetkotto/heka/internal/edit"
)

// typedCommand is a command for the : prompt. The name can be given with a !
// to force it, where that means something.
type typedCommand struct {
	names []string
	doc   string
	force bool // whether it can have a !
	run   func(e *Editor, arg string, force bool) error
}

var typedCommands []typedCommand

func init() {
	typedCommands = []typedCommand{
		{[]string{"write", "w"}, "Write file (to [path])", true, (*Editor).write},
		{[]string{"quit", "q"}, "Close split, or quit if it is the last", true, (*Editor).closeOrLeave},
		{[]string{"write-quit", "wq", "x"}, "Write file, then :quit", true, (*Editor).writeQuit},
		{[]string{"write-all", "wa"}, "Write all changed files", true, func(e *Editor, _ string, force bool) error { return e.writeAll(force) }},
		{[]string{"quit-all", "qa"}, "Quit heka", true, func(e *Editor, _ string, force bool) error { return e.leave(force) }},
		{[]string{"write-quit-all", "wqa", "xa"}, "Write all changed files, then quit heka", true, func(e *Editor, _ string, force bool) error {
			if err := e.writeAll(force); err != nil {
				return err
			}
			return e.leave(false)
		}},
		{[]string{"open", "o", "edit", "e"}, "Open file", false, func(e *Editor, arg string, _ bool) error {
			if arg == "" {
				return errors.New("which file?")
			}
			path, err := expandPath(arg)
			if err != nil {
				return err
			}
			return e.Open(path)
		}},
		{[]string{"read", "r"}, "Put [file] in below the selection (!command: its output)", false, (*Editor).readFile},
		{[]string{"pipe"}, "Replace each selection with what [command] makes of it", false, func(e *Editor, arg string, _ bool) error { return e.pipe(arg) }},
		{[]string{"vsplit", "vs"}, "Split side by side (and open [file])", false, func(e *Editor, arg string, _ bool) error { return e.splitTyped(arg, true) }},
		{[]string{"hsplit", "hs", "sp"}, "Split top and bottom (and open [file])", false, func(e *Editor, arg string, _ bool) error { return e.splitTyped(arg, false) }},
		{[]string{"new", "n"}, "New empty buffer", false, func(e *Editor, _ string, _ bool) error {
			d := newDocument()
			e.docs = append(e.docs, d)
			e.show(d)
			return nil
		}},
		{[]string{"format", "fmt"}, "Format file", false, func(e *Editor, _ string, _ bool) error { return e.format(e.view.doc, formatLimit) }},
		{[]string{"organise-imports", "organize-imports"}, "Add missing imports, remove unused ones", false, func(e *Editor, _ string, _ bool) error { return e.organiseImports(e.view.doc, formatLimit) }},
		{[]string{"sort"}, "Sort selected lines, or multiple selections", false, func(e *Editor, _ string, _ bool) error { return e.sort(false) }},
		{[]string{"sort-reverse", "rsort"}, "Sort in reverse order", false, func(e *Editor, _ string, _ bool) error { return e.sort(true) }},
		{[]string{"reflow"}, "Fit selected text or comment to [columns]", false, (*Editor).reflowTyped},
		{[]string{"naming"}, "Change naming style to [snake, camel, pascal, upper or kebab]", false, func(e *Editor, arg string, _ bool) error { return e.namingCommand(arg) }},
		{[]string{"replace"}, "Replace [regex] with [text] in project, after a look at it ($1: first group)", false, (*Editor).replaceTyped},
		{[]string{"explorer"}, "Go to explorer, or hide it", false, func(e *Editor, _ string, _ bool) error { e.toggleExplorer(); return nil }},
		{[]string{"change-directory", "cd"}, "Go to [directory], with all files open (-: back, none: home)", false, (*Editor).changeDirectory},
		{[]string{"show-directory", "pwd"}, "Show working directory", false, (*Editor).showDirectory},
		{[]string{"session"}, "Open session [name] (add or rm [name], list)", true, (*Editor).sessionTyped},
		{[]string{"reload", "rl"}, "Reload file from disk (can be undone)", true, (*Editor).reload},
		{[]string{"theme"}, "Preview theme, for this session (tab: next)", false, func(e *Editor, arg string, _ bool) error {
			themes := e.options.Themes
			if themes == nil {
				return errors.New("there are no themes")
			}
			if arg != "" {
				if err := e.useTheme(arg); err != nil {
					return err
				}
			}
			e.say("theme is %s (theme = %q in config.toml or :set-theme keeps it)", themes.Current(), themes.Current())
			return nil
		}},
		{[]string{"theme-colours"}, "List the colours of the theme, with the names for them in the settings", false, (*Editor).showColours},
		{[]string{"set-theme"}, "Set theme and save it to config.toml", false, func(e *Editor, arg string, _ bool) error {
			themes := e.options.Themes
			if themes == nil {
				return errors.New("there are no themes")
			}
			if arg != "" {
				if err := e.useTheme(arg); err != nil {
					return err
				}
			}
			if err := themes.Save(); err != nil {
				return err
			}
			e.say("theme is %s, and saved", themes.Current())
			return nil
		}},
		{[]string{"config-open"}, "Open config.toml", false, func(e *Editor, _ string, _ bool) error { return e.openConfig("config") }},
		{[]string{"languages-open"}, "Open languages.toml", false, func(e *Editor, _ string, _ bool) error { return e.openConfig("languages") }},
		{[]string{"config-reload"}, "Reload config.toml and languages.toml", false, func(e *Editor, _ string, _ bool) error { return e.reloadConfig() }},
		{[]string{"encoding"}, "Show encoding, or write file in [encoding]", false, (*Editor).setEncoding},
		{[]string{"xxd"}, "Show file in hex, or as text again (with [options]: change the layout)", false, (*Editor).xxd},
		{[]string{"line-ending"}, "Show line endings, or change all to [lf or crlf]", false, (*Editor).setLineEnding},
		{[]string{"toggle-soft-wrap"}, "Toggle soft wrap", false, func(e *Editor, _ string, _ bool) error { e.toggleSoftWrap(); return nil }},
		{[]string{"toggle-inlay-hints"}, "Toggle inlay hints", false, func(e *Editor, _ string, _ bool) error { e.toggleInlayHints(); return nil }},
		{[]string{"lsp-log"}, "Show language server log", false, func(e *Editor, _ string, _ bool) error { return e.showLog() }},
		{[]string{"lsp-restart"}, "Restart language servers", false, func(e *Editor, _ string, _ bool) error { return e.restartServers() }},
		{[]string{"lsp-stop"}, "Stop language servers", false, func(e *Editor, _ string, _ bool) error {
			if e.stopServers(func(*server) bool { return true }) == 0 {
				return errors.New("no language server is running")
			}
			e.say("language servers stopped: :lsp-restart starts them again")
			return nil
		}},
		{[]string{"move", "mv"}, "Rename or move file", true, (*Editor).moveFile},
		{[]string{"delete"}, "Delete file from disk", true, (*Editor).deleteFile},
		{[]string{"diff"}, "Compare two files or versions (nothing: the last ones)", false, func(e *Editor, arg string, _ bool) error { return e.typedDiff(arg) }},
		{[]string{"git"}, "Run git command (no command: show changes, !: in the terminal)", true, func(e *Editor, arg string, force bool) error { return e.typedGit(arg, force) }},
		{[]string{"shell-stop"}, "Stop running shell command", false, func(e *Editor, _ string, _ bool) error { return e.stopShell() }},
		{[]string{"git-stop"}, "Stop running git command", false, func(e *Editor, _ string, _ bool) error { return e.stopGit() }},
		{[]string{"registers", "reg"}, "Show registers", false, func(e *Editor, _ string, _ bool) error { e.pickRegister(); return nil }},
		{[]string{"tutorial"}, "Open the tutorial", false, func(e *Editor, _ string, _ bool) error { return e.openTutorial() }},
		{[]string{"recover"}, "Recover unsaved changes from last session (!: drop them)", true, (*Editor).recover},
		{[]string{"buffer-next", "bn"}, "Next buffer", false, func(e *Editor, _ string, _ bool) error { e.cycle(1); return nil }},
		{[]string{"buffer-previous", "bp"}, "Previous buffer", false, func(e *Editor, _ string, _ bool) error { e.cycle(-1); return nil }},
		{[]string{"buffer-close", "bc"}, "Close buffer", true, func(e *Editor, _ string, force bool) error { return e.closeBuffer(force) }},
		{[]string{"earlier", "ear"}, "Undo by [count] or time (such as 5m)", false, func(e *Editor, arg string, _ bool) error {
			return e.travelBy(arg, (*edit.History).Earlier, (*edit.History).EarlierBy)
		}},
		{[]string{"later", "lat"}, "Redo by [count] or time (such as 5m)", false, func(e *Editor, arg string, _ bool) error {
			return e.travelBy(arg, (*edit.History).Later, (*edit.History).LaterBy)
		}},
	}
}

var errNoSettings = errors.New("there are no settings")

func (e *Editor) openTutorial() error {
	if e.options.Tutorial == nil {
		return errors.New("there is no tutorial")
	}
	path, err := e.options.Tutorial()
	if err != nil {
		return err
	}
	return e.Open(path)
}

func (e *Editor) openConfig(part string) error {
	s := e.options.Settings
	if s == nil {
		return errNoSettings
	}
	path, err := s.File(part)
	if err != nil {
		return err
	}
	return e.Open(path)
}

func (e *Editor) reloadConfig() error {
	s := e.options.Settings
	if s == nil {
		return errNoSettings
	}
	for _, part := range []string{"config", "languages"} {
		path, err := s.File(part)
		if err != nil {
			return err
		}
		if d, _ := e.docOrPath(path); d != nil && d.Modified() {
			return fmt.Errorf("%s has changes that are not written: use :w there first", d.Name())
		}
	}
	options, err := s.Reload()
	if err != nil {
		return fmt.Errorf("the settings stay as they were: %w", err)
	}
	servers := e.options.Servers
	e.options = options
	if !e.configureServers(servers, options.Servers) {
		_ = e.restartServers() // that there is none for what is open is no error here
	}
	e.newUpkeep()
	e.outdateGit("") // which can be trusted now
	e.refreshColours()
	if !e.configureAll() {
		return nil // the settings of heka are fine, but not those of the project
	}
	e.say("settings read again")
	return nil
}

// takesTheme reports whether a typed command is followed by a theme, to
// complete and to show while it is being typed.
func takesTheme(name string) bool { return name == "theme" || name == "set-theme" }

// takesFile reports whether a typed command is followed by a path, by any of
// its names.
func takesFile(name string) bool {
	name = strings.TrimSuffix(name, "!")
	for _, c := range typedCommands {
		if slices.Contains(c.names, name) {
			return slices.Contains([]string{"open", "vsplit", "hsplit", "write", "write-quit", "move", "read"}, c.names[0])
		}
	}
	return false
}

func (e *Editor) promptCommand() {
	paths, words := pathCompleter(), &gitWords{}
	p := &Prompt{
		Label:    ":",
		about:    e.aboutTyped,
		aboutArg: e.aboutXxd,
		complete: func(line string) (int, []string) { return e.completeTyped(line, paths, words) },
		done:     func(line string) { e.fail(e.runTyped(line)) },
	}
	if themes := e.options.Themes; themes != nil {
		// A theme shows while its name is there, and goes when it is not.
		before := themes.Current()
		back := func() {
			if themes.Current() != before {
				_ = e.useTheme(before)
			}
		}
		p.changed = func(line string) {
			name, arg, _ := strings.Cut(strings.TrimSpace(line), " ")
			if !takesTheme(name) || e.useTheme(strings.TrimSpace(arg)) != nil {
				back()
			}
		}
		p.cancel = back
	}
	e.prompt = p
	p.refresh()
}

// completeTyped returns what a line could go on as: the names of commands, and
// after one of those the themes or files it can take. They replace what is
// there from an offset on.
func (e *Editor) completeTyped(line string, paths func(string) (int, []string), words *gitWords) (from int, items []string) {
	if rest, ok := strings.CutPrefix(line, "!"); ok { // a path, most likely
		from := lastWord(rest)
		at, items := paths(rest[from:])
		return 1 + from + at, items
	}
	name, arg, inArg := strings.Cut(line, " ")
	if !inArg {
		if e.options.GitAliases[name] != "" && !isTyped(name) {
			return 0, e.aliasesFrom(name)
		}
		for _, c := range typedCommands {
			items = append(items, c.names[0])
		}
		slices.Sort(items)
		// An alias such as :bc is not in the name it stands for.
		for _, c := range typedCommands {
			if slices.Contains(c.names[1:], name) {
				return 0, []string{c.names[0]}
			}
		}
		return 0, append(matching(items, name), e.aliasesFrom(name)...)
	}
	name = strings.TrimSuffix(name, "!")
	if alias := e.options.GitAliases[name]; name == "git" || alias != "" && !isTyped(name) {
		before, _ := splitArgs(alias)
		from, items = e.completeGit(words, before, arg)
		return len(line) - len(arg) + from, items
	}
	if name == "diff" { // which takes the same as that of git
		from, items = e.completeGit(words, []string{"diff"}, arg)
		return len(line) - len(arg) + from, items
	}
	if takesTheme(name) && e.options.Themes != nil {
		return len(name) + 1, matching(e.options.Themes.Names(), strings.TrimLeft(arg, " "))
	}
	switch name {
	case "session":
		return e.completeSession(line, arg)
	case "xxd":
		from, items = e.completeXxd(arg, paths)
		return len(line) - len(arg) + from, items
	case "change-directory", "cd":
		path := strings.TrimLeft(arg, " ")
		from, items = paths(path)
		return len(line) - len(path) + from, onlyDirectories(items)
	case "encoding":
		return len(name) + 1, matching(charset.Names, strings.TrimLeft(arg, " "))
	case "naming":
		var styles []string
		for _, n := range namingStyles {
			styles = append(styles, n.name)
		}
		return len(name) + 1, matching(styles, strings.TrimLeft(arg, " "))
	case "line-ending":
		return len(name) + 1, matching([]string{"lf", "crlf"}, strings.TrimLeft(arg, " "))
	}
	if takesFile(name) {
		path := strings.TrimLeft(arg, " ")
		from, items = paths(path)
		return len(line) - len(path) + from, items
	}
	return 0, nil
}

// matching returns the names that have part in them, those that start with it
// first. Case and the kind of separator do not count.
func matching(names []string, part string) []string {
	plain := func(s string) string { return strings.NewReplacer("-", "_", " ", "_").Replace(strings.ToLower(s)) }
	part = plain(part)
	var first, rest []string
	for _, n := range names {
		switch i := strings.Index(plain(n), part); {
		case i == 0:
			first = append(first, n)
		case i > 0:
			rest = append(rest, n)
		}
	}
	return append(first, rest...)
}

// runTyped runs a line from the : prompt.
func (e *Editor) runTyped(line string) error {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	if n, err := strconv.Atoi(line); err == nil {
		e.jump(func() { e.gotoLine(n) })
		return nil
	}
	if rest, ok := strings.CutPrefix(line, "!"); ok {
		return e.shellTyped(rest)
	}
	name, arg, _ := strings.Cut(line, " ")
	name, force := strings.CutSuffix(name, "!")
	for _, c := range typedCommands {
		if slices.Contains(c.names, name) {
			if force && !c.force {
				return fmt.Errorf("%s cannot be forced with a !, use it without", name)
			}
			return c.run(e, strings.TrimSpace(arg), force)
		}
	}
	if alias := e.options.GitAliases[name]; alias != "" {
		return e.typedGit(alias+" "+arg, force)
	}
	return fmt.Errorf("no such command: %s", name)
}

// write saves the document. With a path it takes that as its name, unless
// there is such a file already.
func (e *Editor) write(arg string, force bool) error {
	d := e.view.doc
	if e.view.isPanel() { // which would be a file from then on, and no panel any more
		return errors.New("this is a list of files, and none to write")
	}
	if arg != "" {
		path, err := expandPath(arg)
		if err == nil {
			path, err = filepath.Abs(path)
		}
		if err != nil {
			return err
		}
		if path != d.path {
			// Of two documents with one file each would write over the other.
			open := e.asOpened(path)
			for _, o := range e.docs {
				if o != d && o.path != "" && (o.path == open || sameButCase(o.path, path)) {
					return fmt.Errorf("%s is open: close it first", o.Name())
				}
			}
			if _, err := os.Lstat(path); err == nil && !force {
				return fmt.Errorf("%s exists: use :w! to replace it", arg)
			}
			was, disk, lang := d.path, d.disk, d.syntax.lang
			// The servers know it by the new name before it is written: what they change
			// then, such as its imports, is for the file that it is to be.
			undo := func() {}
			e.rename(d, path, func() {
				d.disk = diskState{}
				if d.hex == nil {
					d.detectLanguage()
				}
				e.configure(d)
				if was == "" {
					undo = e.configureUnnamed(d)
				}
			})
			if err := e.save(d, force); err != nil {
				e.rename(d, was, func() {
					d.disk = disk
					undo()
					if d.hex == nil {
						d.syntax = structure{lang: lang, asked: -1}
					}
					e.configure(d)
				})
				return err
			}
			d.fixed = false // it is a file now
			for i := range d.unsaved {
				d.unsaved[i].foreign = true
			}
			return nil
		}
	}
	return e.save(d, force)
}

// rename gives a document another path, also at the servers. f sets what goes with that.
func (e *Editor) rename(d *Document, path string, f func()) {
	e.detach(d)
	d.path = path
	f()
	if d.hex == nil { // or it has no language
		e.parse(d)
		e.attach(d)
	}
}

func (e *Editor) save(d *Document, force bool) error {
	defer e.startSaving()()
	e.notFormatted = nil
	switch {
	case d.path == "":
		return errors.New("the document has no file name: give one, as in :w name")
	case d.hex != nil:
		if err := e.hexDone(d); err != nil {
			return err
		}
	case !d.fixed: // what git has is written as it is
		e.notFormatted = e.beforeSave(d) // which is no reason to lose the text
		e.tidy(d)
	}
	fresh := !d.disk.exists
	if fresh {
		if _, _, err := e.willChangeFiles(saveLimit, fileChange{to: d.path}); err != nil && e.notFormatted == nil {
			e.notFormatted = err
		}
	}
	err := d.save(force)
	if errors.Is(err, disk.ErrChanged) {
		return fmt.Errorf("%w: use :w! to write over that, or :reload! to take it", err)
	}
	if err != nil {
		return err
	}
	d.tellSaved()
	if d.hex != nil {
		d.hex.side, d.encoding = e.synced(d)
		d.encoded = d.encoding
		d.hex.side.history.MarkSaved()
	}
	d.git.stale = true
	e.outdateExplorerFor(d.path)
	if f := d.git.file; f != nil && e.gitWatcher != nil {
		e.gitWatcher.ask(f.Repo.Root)
	}
	for _, s := range d.servers {
		e.outdate(s, pulls) // some only look at files that are written
	}
	if fresh {
		e.didChangeFiles(fileChange{to: d.path})
	}
	e.keep(d)
	if d.hex != nil {
		e.say("%s written, %d bytes", d.Name(), len(d.hex.data))
		return nil
	}
	if isEditorConfig(d.path) && !e.configureAll() {
		return nil // the mistake says more
	}
	e.say("%s written, %d lines%s", d.Name(), lastLine(d.text)+1, e.butNotFormatted())
	return nil
}

// writeAll writes all it can: a file that cannot be written is no reason to leave out others.
func (e *Editor) writeAll(force bool) error {
	defer e.startSaving()()
	n, not := 0, ""
	var failed []string
	for _, d := range slices.Clone(e.docs) { // a server can open more while it is asked
		if !d.Modified() {
			continue
		}
		if err := e.save(d, force); err != nil {
			failed = append(failed, d.Name()+": "+err.Error())
			continue
		}
		n++
		not = cmp.Or(not, e.butNotFormatted())
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d file(s) written, but not %s", n, strings.Join(failed, "; "))
	}
	e.say("%d file(s) written%s", n, not)
	return nil
}

// splitTyped splits the view, to show a file if its path was typed.
func (e *Editor) splitTyped(arg string, beside bool) error {
	path, err := expandPath(arg)
	if err != nil {
		return err
	}
	return e.openSplit(path, beside)
}

func (e *Editor) openSplit(path string, beside bool) error {
	if err := e.splitView(beside); err != nil || path == "" {
		return err
	}
	if err := e.Open(path); err != nil {
		return errors.Join(err, e.closeView())
	}
	return nil
}

// writeQuit writes the file, and closes the view that it was typed in. A slow formatter leaves
// time for something else to come into view, such as the message of a commit: nobody has seen
// that yet, and closing it could be what makes the commit.
func (e *Editor) writeQuit(arg string, force bool) error {
	v, d := e.view, e.view.doc
	if err := e.write(arg, force); err != nil {
		return err
	}
	if e.view != v || v.doc != d {
		e.say("%s written, but not closed: %s came up meanwhile", d.Name(), e.view.doc.Name())
		return nil
	}
	return e.closeOrLeave("", false)
}

func (e *Editor) closeOrLeave(_ string, force bool) error {
	if e.view.doc.commit != nil {
		return e.endCommit(force)
	}
	if e.view.doc.output {
		e.closeSaid()
		return nil
	}
	if c := e.view.compared; c != nil && c.alone {
		return e.leave(force)
	}
	if len(e.fileViews()) > 1 || e.view.isPanel() { // or this ends a comparison
		return e.closeView() // the document stays, so there is nothing to lose
	}
	return e.leave(force)
}

// leave quits, unless that would lose changes.
func (e *Editor) leave(force bool) error {
	if !force {
		if err := e.leaveCommit(); err != nil {
			return err
		}
		if d := e.toSolve; d != nil && len(d.Conflicts()) > 0 {
			// git puts back the file as it was if it is not solved.
			return fmt.Errorf("%s left: :q! leaves all of the file for later", countedConflicts(len(d.Conflicts())))
		}
		var names []string
		for _, d := range e.docs {
			if d.Modified() {
				names = append(names, d.Name())
			}
		}
		if len(names) > 0 {
			return fmt.Errorf("not written: %s (use :wqa to write, or :q! to lose the changes)", strings.Join(names, ", "))
		}
	}
	e.quit = true
	return nil
}

func (e *Editor) closeBuffer(force bool) error {
	if e.view.isPanel() {
		return e.closeView()
	}
	d := e.view.doc
	if d.commit != nil {
		return e.endCommit(force)
	}
	if c := e.view.compared; c != nil && d.fixed {
		e.endCompare(c)
		return nil
	}
	if d.Modified() && !force {
		return fmt.Errorf("%s is not written: use :bc! to lose the changes", d.Name())
	}
	e.close(d)
	return nil
}

// close takes a document out of the views, and lets go of it.
func (e *Editor) close(d *Document) {
	if len(e.docs) == 1 {
		e.docs = append(e.docs, newDocument())
	}
	e.keep(d)
	i := slices.Index(e.docs, d)
	next := e.docs[(i+1)%len(e.docs)]
	if slices.Contains(e.docs, e.last) && e.last != d {
		next = e.last
	}
	if e.view.doc == d {
		e.show(next)
	}
	for _, v := range e.views {
		if v.doc == d {
			e.showIn(v, next)
		}
	}
	e.leavePlaces(d)
	e.detach(d)
	e.docs = slices.Delete(e.docs, i, i+1)
	e.last = nil
	e.forgetGit()
}

// reload takes the text from the file. It is a change like any other, so
// what was there can be had back by undoing.
func (e *Editor) reload(_ string, force bool) error {
	d := e.view.doc
	if d.path == "" {
		return errors.New("the document has no file")
	}
	if d.Modified() && !force {
		return errors.New("there are changes that are not written: use :reload! to replace them")
	}
	fresh, err := openDocument(d.path)
	if err != nil {
		return err
	}
	if !fresh.disk.exists {
		return errors.New("the file no longer exists")
	}
	if err := e.replaceText(d, fresh); err != nil {
		return err
	}
	e.say("%s read again", d.Name())
	return nil
}

// difference returns the change from a to b as the one part between what is
// the same at both ends, which keeps the cursor in place for most edits.
func difference(a, b string) []edit.Change {
	start := 0
	for start < min(len(a), len(b)) && a[start] == b[start] {
		start++
	}
	for start > 0 && start < len(a) && !startsChar(a[start]) || start > 0 && start < len(b) && !startsChar(b[start]) {
		start--
	}
	end := 0
	for end < min(len(a), len(b))-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	for end > 0 && !startsChar(a[len(a)-end]) {
		end--
	}
	if start+end == len(a) && len(a) == len(b) {
		return nil
	}
	return []edit.Change{{From: start, To: len(a) - end, Text: b[start : len(b)-end]}}
}

func startsChar(b byte) bool { return b&0xc0 != 0x80 }

func (e *Editor) travelBy(arg string,
	steps func(*edit.History, int) (edit.Transaction, bool),
	by func(*edit.History, time.Duration) (edit.Transaction, bool),
) error {
	f := func(h *edit.History) (edit.Transaction, bool) { return steps(h, 1) }
	if n, err := strconv.Atoi(arg); err == nil && n > 0 {
		f = func(h *edit.History) (edit.Transaction, bool) { return steps(h, n) }
	} else if d, err := time.ParseDuration(arg); err == nil && d > 0 {
		f = func(h *edit.History) (edit.Transaction, bool) { return by(h, d) }
	} else if arg != "" {
		return fmt.Errorf("%q is neither a number of changes nor a time such as 30s, 5m or 1h", arg)
	}
	e.travel("there is no other state that way", f)
	return nil
}

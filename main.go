// Command heka is a selection-first modal text editor for the terminal.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/health"
	"github.com/jfetkotto/heka/internal/hexdump"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/tutorial"
	"github.com/jfetkotto/heka/internal/ui"
	"github.com/jfetkotto/heka/internal/version"
)

const usage = `usage: heka [file ...]
       heka diff A B        compare two files, or two versions that git has
       heka diff main       the same for the files as they are now and a version
       heka diff main -- a.go rtl/
       heka merge           list the files with merge conflicts
       heka merge BASE OURS THEIRS FILE
                            solve them in one file, for git mergetool
       heka xxd FILE ...    show files in hex, to look at or to change
       heka xxd -g 4 -c 8 -e FILE
                            the same in little-endian groups of 4, and 8 in a row
                            (-d has decimal offsets, and -o N adds N to them)
       heka session         open what was open last in this project
       heka session NAME    open a session, from any directory (:session add NAME
                            in heka makes one)
       heka session list    list them
       heka setup           write the config files with the default settings
       heka setup update    add the settings that the config files do not have
       heka health          say what works here, and what is missing
       heka health go       the same for a language, or for a file
       heka tutorial        learn heka by using it, from where you left off
       heka tutorial restart
       heka version
       heka help

In the editor, :q quits and :w writes the file. To open a file with the name of
a command, write it as ./setup.
`

func main() {
	run, err := command(os.Args[1:])
	if err != nil {
		fmt.Fprintf(harmless{os.Stderr}, "heka: %v\n\n%s", err, usage)
		os.Exit(2)
	}
	if err := run(); err != nil {
		fmt.Fprintln(harmless{os.Stderr}, "heka:", err)
		os.Exit(1)
	}
}

// harmless has all that is written to it do nothing to a terminal but to show. Names of files and
// settings are in much of what heka says, and those of a repository can be made to do more.
type harmless struct{ io.Writer }

func (h harmless) Write(b []byte) (int, error) {
	_, err := io.WriteString(h.Writer, term.Harmless(string(b)))
	return len(b), err
}

// command returns what the arguments ask for. Commands are plain words. The
// only options are those that people try with any program: -h and --help, and --
// before the names of files.
func command(args []string) (run func() error, err error) {
	if len(args) == 0 {
		return func() error { return ui.Run(nil) }, nil
	}
	show := func(s string) func() error {
		return func() error { _, err := fmt.Print(s); return err }
	}
	first, rest := args[0], args[1:]
	switch first {
	case "setup":
		if len(rest) == 1 && rest[0] == "update" {
			return func() error { return update(harmless{os.Stdout}) }, nil
		}
		run = setup
	case "health":
		if len(rest) <= 1 {
			return func() error { return health.Report(os.Stdout, strings.Join(rest, "")) }, nil
		}
	case "diff":
		return func() error { return compare(rest) }, nil
	case "merge":
		if len(rest) == 0 {
			return conflicts, nil
		}
		if len(rest) != 4 {
			return nil, errors.New("heka merge takes nothing, or what git mergetool has: BASE OURS THEIRS FILE")
		}
		return func() error { return merge(rest[1], rest[2], rest[3]) }, nil
	case "xxd":
		if _, files, err := hexdump.Default.Change(rest, hexdump.Default.Group); err != nil {
			return nil, err
		} else if len(files) == 0 {
			return nil, errors.New("which file is to be shown in hex?")
		}
		return func() error {
			return ui.RunWith(func(ed *editor.Editor) error { return ed.ShowHex(rest) })
		}, nil
	case "session":
		if len(rest) > 1 {
			return nil, errors.New("heka session takes one name, or list: in heka, :session add and :session rm make and remove them")
		}
		return func() error { return session(strings.Join(rest, "")) }, nil
	case "tutorial":
		if len(rest) == 0 || len(rest) == 1 && rest[0] == "restart" {
			return func() error { return learn(len(rest) > 0) }, nil
		}
	case "version":
		run = show("heka " + version.String() + "\n")
	case "help", "-h", "--help":
		run = show(usage)
	case "--":
		return func() error { return ui.Run(rest) }, nil
	default:
		if strings.HasPrefix(first, "-") {
			return nil, fmt.Errorf("there is no %s", first)
		}
		return func() error { return ui.Run(args) }, nil
	}
	if len(rest) > 0 {
		return nil, fmt.Errorf("there is no %s %s", first, strings.Join(rest, " "))
	}
	return run, nil
}

// compare shows what differs. What is wrong with the names is said before anything else,
// for that to stay in the terminal.
func compare(args []string) error {
	git.Started()
	settings := trust()
	d, err := editor.FindDiff(context.Background(), ".", args)
	if err != nil {
		return err
	}
	if d.Empty() {
		fmt.Println("nothing differs")
		return settings // which nothing else would tell, and which can be why
	}
	d.Alone = true
	return ui.RunWith(func(ed *editor.Editor) error { return ed.ShowDiff(d) })
}

// trust reads which repositories the settings trust, for what asks git before the editor runs. In
// others git leaves out what could run a program of theirs, such as changes in a submodule.
func trust() error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	cfg, err := config.Load(dir)
	if err != nil {
		return err
	}
	if err := git.Trust(cfg.Editor.Git.TrustedRepositories); err != nil {
		return fmt.Errorf("config.toml: %w", err)
	}
	return nil
}

// conflicts lists what there is to merge.
func conflicts() error {
	git.Started()
	ctx := context.Background()
	repo, _, err := git.Find(ctx, ".")
	if err != nil {
		return err
	}
	if left, err := repo.Conflicted(ctx); err != nil || !left {
		if err == nil {
			fmt.Println("no file has conflicts")
		}
		return err
	}
	return ui.RunWith(func(ed *editor.Editor) error { ed.ShowConflicts(); return nil })
}

// merge has a file merged for git mergetool, which goes by the error.
func merge(ours, theirs, file string) error {
	git.Started()
	m, err := editor.FindMerge(ours, theirs, file)
	if err != nil {
		return err
	}
	if err := ui.RunWith(func(ed *editor.Editor) error { return ed.ShowMerge(m) }); err != nil {
		return err
	}
	return m.Solved()
}

// session opens a session, or lists them. One that is not there is said before anything else,
// for that to stay in the terminal.
func session(name string) error {
	list, err := ui.Sessions()
	if err != nil {
		return err
	}
	if name == "list" {
		if len(list) == 0 {
			fmt.Println("there are no sessions")
		}
		fmt.Fprint(harmless{os.Stdout}, editor.SessionList(list, time.Now()))
		return nil
	}
	s, err := editor.FindSession(list, name)
	if err != nil {
		return err
	}
	return ui.RunWith(func(ed *editor.Editor) error { return ed.OpenSession(s) })
}

// learn opens the tutorial, in its own directory for the lists of files to be about that.
func learn(restart bool) error {
	dir, err := tutorial.Dir()
	if err != nil {
		return err
	}
	path, err := tutorial.Write(dir, restart)
	if err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return ui.Run([]string{path})
}

func setup() error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	var old, failed []error
	for _, file := range config.Files {
		path, err := config.Setup(dir, file)
		switch {
		case errors.Is(err, fs.ErrExist):
			old = append(old, err)
		case err != nil:
			failed = append(failed, err)
		default:
			fmt.Fprintln(harmless{os.Stdout}, "wrote", path)
		}
	}
	if len(old) == len(config.Files) {
		return errors.Join(old...)
	}
	return errors.Join(failed...)
}

// update adds what is missing to the files with settings, and says what is out
// of date in them.
func update(w io.Writer) error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	var errs []error
	for _, file := range config.Files {
		errs = append(errs, updateFile(w, dir, file))
	}
	return errors.Join(errs...)
}

func updateFile(w io.Writer, dir, file string) error {
	u, err := config.Update(dir, file)
	if err != nil {
		return err
	}
	list := func(title string, names []string) {
		if len(names) > 0 {
			fmt.Fprintf(w, "%s\n  %s\n", title, strings.Join(names, "\n  "))
		}
	}
	switch {
	case u.Created:
		fmt.Fprintln(w, "wrote", u.Path)
	case len(u.Added) > 0:
		list("added to "+u.Path+":", u.Added)
	case len(u.NotAdded) == 0:
		fmt.Fprintln(w, u.Path, "has every setting")
	}
	list("missing, but to be added by hand, as their table is not written as [table]:", u.NotAdded)
	var unknown []string
	for _, n := range u.Unknown {
		unknown = append(unknown, fmt.Sprintf("line %d: %s", n.Line, n.Name))
	}
	list("out of date or misspelt, and left as they are:", unknown)
	if u.Invalid != nil {
		fmt.Fprintf(w, "not right:\n  %s:%v\n", file, u.Invalid)
	}
	if len(u.Unknown) > 0 || u.Invalid != nil {
		fmt.Fprintln(w, "heka uses the defaults for everything in", file, "until this is put right")
	}
	return nil
}

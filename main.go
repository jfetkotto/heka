// Command heka is a selection-first modal text editor for the terminal.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/ui"
	"github.com/jfetkotto/heka/internal/version"
)

const usage = `usage: heka [file ...]
       heka setup           write a config file with the default settings
       heka setup update    add the settings that the config file does not have
       heka version
       heka help

In the editor, :q quits and :w writes the file. To open a file with the name of
a command, write it as ./setup.
`

func main() {
	run, err := command(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "heka: %v\n\n%s", err, usage)
		os.Exit(2)
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "heka:", err)
		os.Exit(1)
	}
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
			return func() error { return update(os.Stdout) }, nil
		}
		run = setup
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

func setup() error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	path, err := config.Setup(dir)
	if err == nil {
		fmt.Println("wrote", path)
	}
	return err
}

// update adds what is missing to the config file, and says what is out of date
// in it.
func update(w io.Writer) error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	u, err := config.Update(dir)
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
		fmt.Fprintf(w, "not right:\n  config.toml:%v\n", u.Invalid)
	}
	if len(u.Unknown) > 0 || u.Invalid != nil {
		fmt.Fprintln(w, "heka uses the defaults for everything until this is put right")
	}
	return nil
}

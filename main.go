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
       heka setup             write a config file with the default settings
       heka setup --update    add the settings that the config file does not have
       heka version

In the editor, :q quits and :w writes the file.
`

func main() {
	args := os.Args[1:]
	if len(args) == 2 && args[0] == "setup" && args[1] == "--update" {
		if err := update(os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "heka:", err)
			os.Exit(1)
		}
		return
	}
	if len(args) == 1 {
		switch args[0] {
		case "version":
			fmt.Println("heka", version.String())
			return
		case "setup":
			if err := setup(); err != nil {
				fmt.Fprintln(os.Stderr, "heka:", err)
				os.Exit(1)
			}
			return
		case "-h", "--help":
			fmt.Print(usage)
			return
		}
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	} else if len(args) > 0 && strings.HasPrefix(args[0], "-") {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := ui.Run(args); err != nil {
		fmt.Fprintln(os.Stderr, "heka:", err)
		os.Exit(1)
	}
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

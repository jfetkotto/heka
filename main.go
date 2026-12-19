// Command heka is a selection-first modal text editor for the terminal.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/ui"
	"github.com/jfetkotto/heka/internal/version"
)

const usage = `usage: heka [file ...]
       heka setup      write a config file with the default settings
       heka version

In the editor, :q quits and :w writes the file.
`

func main() {
	args := os.Args[1:]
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

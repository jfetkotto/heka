// Command heka is a selection-first modal text editor for the terminal.
package main

import (
	"fmt"
	"os"

	"github.com/jfetkotto/heka/internal/version"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println("heka", version.String())
		return
	}
	fmt.Fprintln(os.Stderr, "heka cannot edit files yet; see docs/roadmap.md")
	os.Exit(1)
}

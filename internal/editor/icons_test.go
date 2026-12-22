package editor

import (
	"os"
	"testing"

	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/text"
)

func TestIcons(t *testing.T) {
	x := icons{}
	for name, want := range map[string]icon{
		"a.go": goIcon, "go.mod": goIcon, "top.sv": chipIcon, "defs.SVH": chipIcon, "wave.vcd": chipIcon, "run.sh": shellIcon, ".bashrc": shellIcon,
		"Dockerfile": dockerIcon, "CMakeLists.txt": cmakeIcon, "notes.txt": textIcon, "x.tar.gz": archiveIcon, "LICENSE": bookIcon, ".gitignore": gitIcon,
		"Makefile": iconsByLanguage["make"], "README.md": iconsByLanguage["markdown"], "a.tcl": iconsByLanguage["tcl"], "a.gleam": codeIcon,
		"nothing": fileIcon, "x.unknown": fileIcon, ".hidden": fileIcon, "": fileIcon, "a.": fileIcon,
	} {
		for range 2 { // it is remembered after the first time
			if got := x.of(name); got != want {
				t.Errorf("%q has %+q, want %+q", name, got, want)
			}
		}
	}
	for name := range iconsByLanguage {
		if l := syntax.Lookup(name); l == nil || l.Name != name {
			t.Errorf("there is no language %s", name)
		}
	}
	for _, all := range []map[string]icon{iconsByName, iconsByEnding, iconsByLanguage} {
		for name, i := range all {
			if len([]rune(i.symbol)) != 1 || text.Width(i.symbol) != 1 || i.scope == "" {
				t.Errorf("%s has %+q", name, i)
			}
		}
	}
}

func TestExplorerIcons(t *testing.T) {
	project(t, "a.go=x\n", "d/b.sv=x\n", "e/c=x\n")
	if err := os.Symlink("a.go", "link"); err != nil {
		t.Fatal(err)
	}
	e := explorerTest(t)
	e.options.Icons = true
	feed(t, e, "jl")
	calm(t, e)
	want := "top\n>" + openFolderIcon + " d/\n  " + chipIcon.symbol + " b.sv\n" + folderIcon + " e/\n" + goIcon.symbol + " a.go\n" + linkIcon.symbol + " link"
	wantTree(t, e, want)
	// The cursor is on the name, and what is done with a row does not go by its text.
	if got := e.view.doc.text.Text(e.cursor(e.view), e.view.doc.text.Len())[:2]; got != "d/" {
		t.Errorf("the cursor is at %q", got)
	}
	// Wherever it goes it is never on an icon, as that can be wider than its column.
	for _, keys := range []string{"gg", "j", "j", "j", "k", "ge", "k", "2k", "ggj", "gh", "<home>", "h", "l"} {
		feed(t, e, keys)
		calm(t, e)
		x := e.explorer
		at := e.cursor(e.view)
		if r := x.rows[x.doc.text.Line(at)]; at != x.doc.text.LineStart(x.doc.text.Line(at))+r.at {
			t.Errorf("after %s the cursor is at %d in the row of %s", keys, at-x.doc.text.LineStart(x.doc.text.Line(at)), r.Name)
		}
	}
	feed(t, e, "gg/b.sv<ret><ret>")
	if got := shownNames(e); got != "tree | >d/b.sv" {
		t.Errorf("shown are %s", got)
	}
	// Without them it is as it was.
	e.options.Icons = false
	feed(t, e, " e")
	wantTree(t, e, "top\n▾ d/\n>    b.sv\n▸ e/\n  a.go\n  link")
}

package editor

import (
	"strings"
	"testing"
)

// A file can be read again while there is a list of places in it.
func TestFileChangesUnderList(t *testing.T) {
	const line = "alpha beta gamma\n"
	long := strings.Repeat(line, 200)
	for name, open := range map[string]func(*Editor){
		"diagnostics": (*Editor).pickDiagnostic,
		"workspace":   (*Editor).pickWorkspaceDiagnostic,
		"jumps":       (*Editor).pickJump,
		"marks":       (*Editor).pickMark,
		"undo":        (*Editor).pickUndo,
	} {
		for text, want := range map[string]string{"short\n": "", "new\n" + long: "f.go:151:7"} {
			project(t, "go.mod=", "f.go="+long)
			e := withServers(t, testServer())
			e.Resize(160, 40)
			feed(t, e, ":open f.go<ret>")
			until(t, e, "ready", allReady(e))
			d := e.view.doc
			feed(t, e, "150ggix<esc>u6lMagg150gg6l")
			publish(t, e, d.servers[0], "f.go", -1, diag(1, 149, 6, 10, "m"))
			open(e)
			if e.picker == nil {
				t.Fatalf("%s: there is no list: %s", name, e.status)
			}
			e.picker.Preview()
			writeTestFile(t, "f.go", text, 0o644)
			if err := e.reload("", true); err != nil {
				t.Fatal(err)
			}
			e.settle()
			e.picker.Preview()
			e.picker.Diff()
			feed(t, e, "<ret>")
			if to := e.view.sel.Primary().To(); to > d.text.Len() {
				t.Errorf("%s: the selection ends at %d of %d", name, to, d.text.Len())
			}
			if (name == "diagnostics" || name == "workspace") && want != "" {
				wantAt(t, e, want)
			}
		}
	}
}

// The items of the undo tree stay what they were when there are more changes.
func TestUndoListGoesOn(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "f.txt", "a\n", 0o644)
	e := openTest(t, "f.txt")
	feed(t, e, "ione <esc>itwo <esc>:w<ret><space>u<down>")
	writeTestFile(t, "f.txt", "something else\n", 0o644)
	if err := e.reload("", false); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "<ret>")
	if got := e.view.doc.text.String(); got != "one a\n" {
		t.Errorf("it goes to %q", got)
	}
}

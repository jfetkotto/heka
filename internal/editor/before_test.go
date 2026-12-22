package editor

import (
	"strings"
	"testing"
)

const longLine = "alpha beta gamma\n"

// openLong opens a file with 200 lines.
func openLong(t *testing.T) *Editor {
	t.Helper()
	t.Chdir(t.TempDir())
	writeTestFile(t, "f.txt", strings.Repeat(longLine, 200), 0o644)
	e := openTest(t, "f.txt")
	e.Resize(160, 40)
	return e
}

// reread has something else change that file, which is then read again.
func reread(t *testing.T, e *Editor, s string) {
	t.Helper()
	writeTestFile(t, "f.txt", s, 0o644)
	if err := e.reload("", false); err != nil {
		t.Fatal(err)
	}
	e.settle()
}

// A file can be read again while keys are typed for something that began before that.
func TestFileChangesWhileTyping(t *testing.T) {
	for _, before := range []string{"150j/al", "150j?al", "%sal", "%Sal", "150jgw", "150jz", "150jms", "150jf", "150jr", "150j:12", "150jvG/al", "150j|x"} {
		for _, after := range []string{"p", "<esc>", "<ret>", "<backspace>"} {
			for _, text := range []string{"short\n", "", strings.Repeat("other\n", 300)} {
				func() {
					e := openLong(t)
					defer func() {
						if p := recover(); p != nil {
							t.Errorf("%s, then %q and %s: %v", before, text[:min(len(text), 6)], after, p)
						}
					}()
					feed(t, e, before)
					reread(t, e, text)
					feed(t, e, after)
					if to := e.view.sel.Primary().To(); to > e.view.doc.text.Len() {
						t.Errorf("%s, then %s: the selection ends at %d of %d", before, after, to, e.view.doc.text.Len())
					}
				}()
			}
		}
	}
}

// What a prompt goes back to is what was selected, wherever that is by then.
func TestPromptGoesBack(t *testing.T) {
	for _, keys := range []string{"/beta", "sbeta"} {
		e := openLong(t)
		feed(t, e, "150gg4lvll"+keys)
		reread(t, e, "new\n"+strings.Repeat(longLine, 200))
		feed(t, e, "<esc>")
		if r := e.view.sel.Primary(); e.view.doc.text.Line(r.From()) != 150 || r.Len() != 3 {
			t.Errorf("%s goes back to %v in line %d", keys, r, e.view.doc.text.Line(r.From())+1)
		}
	}
}

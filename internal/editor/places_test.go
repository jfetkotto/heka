package editor

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// at returns where the cursor is, as file:line:column.
func at(e *Editor) string {
	t := e.view.doc.text
	off := e.cursor(e.view)
	line := t.Line(off)
	return strings.Join([]string{e.view.doc.Name(), string(rune('1' + line)), string(rune('1' + off - t.LineStart(line)))}, ":")
}

func TestJumps(t *testing.T) {
	project(t, "a=one\ntwo\nthree\nfour\nfive\n", "b=x\ny\nz\n")
	e := newTest(t, "#[|]#")
	if err := e.Open("a"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ keys, at string }{
		{"<C-o>", "a:1:1"}, // there are none, as the empty document is gone
		{"l3gg", "a:3:1"},
		{"/five<ret>", "a:5:4"},
		{"hk", "a:4:3"},
		{"<C-o>", "a:3:1"},
		{"<C-o>", "a:1:2"},
		{"<C-o>", "a:1:2"},
		{"<C-i>", "a:3:1"},
		{"<tab>", "a:4:3"}, // where it went back from
		{"<C-i>", "a:4:3"},
		{"2<C-o>", "a:1:2"},
		{"2<C-i>", "a:4:3"},
		{":open b<ret>j", "b:2:1"},
		{"<C-o>", "a:4:3"},
		{"<C-i>", "b:2:1"},
		{"2<C-o>", "a:3:1"},
		{"ge", "a:5:1"}, // drops what was gone back from
		{"<C-i>", "a:5:1"},
		{"<C-o>", "a:3:1"},
		{"<C-i>", "a:5:1"},
		{"/none<ret>/five<ret>", "a:5:4"}, // neither goes to another line
		{"<C-o>", "a:3:1"},
		{"ggOnew<ret>new<esc>ge<C-o><C-o>", "a:5:1"}, // it moved with the text
		{"gg:open b<ret>:open a<ret>:bc!<ret><C-o>", "a:1:1"},
	} {
		feed(t, e, c.keys)
		if got := at(e); got != c.at {
			t.Errorf("after %s it is at %s, want %s", c.keys, got, c.at)
		}
	}
}

// The text of a line is looked for from where it was, in either direction and only so far.
func TestFindLine(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 3))
	for range 2 {
		lines := make([]string, 9000)
		for i := range lines {
			lines[i] = []string{"", "  ", "}", fmt.Sprint("some ", r.IntN(3000)), fmt.Sprint("other ", r.IntN(20)), strings.Repeat("long ", 100) + fmt.Sprint(r.IntN(5))}[r.IntN(6)]
		}
		d := &Document{}
		for range 3 {
			lines = slices.Delete(lines, 20, 20+r.IntN(900)) // for what it knows of the last text to be wrong
			d.text = text.New(strings.Join(lines, "\n"))
			for range 60 {
				p := &place{line: r.IntN(9500), text: lineText(d, r.IntN(len(lines)))}
				if r.IntN(3) == 0 {
					p.line = max(d.text.Lines()/2+r.IntN(5000)-2500, 0)
				}
				want := min(p.line, lastLine(d.text))
				if strings.TrimSpace(p.text) != "" {
					near := 2000
					for i := range lines {
						if by := max(i-p.line, p.line-i); by < near && lineText(d, i) == p.text {
							want, near = i, by
						}
					}
				}
				if got := p.findLine(d); got != want {
					t.Fatalf("%q is looked for from line %d and found at %d, want %d", p.text, p.line, got, want)
				}
			}
		}
	}
}

// Each of them is looked for in many lines when the file is opened, if it is another by then.
func TestManyPlacesInChangedFile(t *testing.T) {
	const n = 3000
	some := strings.Repeat("\tsome bar here\n", 8000)
	project(t, "a="+some+strings.Repeat("\tsome foo here\n", n)+some, "b=x\n")
	e := quickTest(t, "foo", "b")
	if got := len(e.quick.entries); got != n {
		t.Fatalf("there are %d places", got)
	}
	writeTestFile(t, "a", strings.ReplaceAll(some+strings.Repeat("\tsome foo here\n", n)+some, "\t", "  "), 0o644)
	began := time.Now()
	feed(t, e, "]q")
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("it took %v", took)
	}
	wantAt(t, e, "a:8001:7")
}

// A panel is no place to come back to: it would be shown in place of the file.
func TestNoPlacesInPanels(t *testing.T) {
	project(t, "a=foo\nfoo\n", "b=foo\n")
	for name, open := range map[string]func() *Editor{
		"explorer": func() *Editor { return explorerTest(t, "a") },
		"quicklist": func() *Editor {
			e := quickTest(t, "foo", "a")
			feed(t, e, "<C-w>j")
			return e
		},
	} {
		for keys, says := range map[string]string{
			"Mx": "marks and jumps are for files", "'x": "there is no mark", " m": "there are no marks yet",
			"ge j": "there are no jumps yet", "ge<C-o>": "nowhere to go back to", "": "marks and jumps are for files",
		} {
			e := open()
			if !e.view.isPanel() {
				t.Fatalf("%s: the keys go to %s", name, shownNames(e))
			}
			views := shownNames(e)
			feed(t, e, keys)
			if keys == "" {
				e.run(commands["save_jump"]) // the key for it does something else in the explorer
			}
			if got, _ := e.Status(); !strings.Contains(got, says) {
				t.Errorf("%s: %s says %q, want %q", name, keys, got, says)
			}
			if got := shownNames(e); got != views || e.picker != nil {
				t.Errorf("%s: %s shows %s, want %s", name, keys, got, views)
			}
		}
	}
}

func TestJumpPicker(t *testing.T) {
	project(t, "a=1\n2\n3\n4\n5\n6\n")
	e := newTest(t, "#[|]#")
	e.Resize(100, 20)
	if err := e.Open("a"); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "<space>j")
	if e.picker != nil {
		t.Error("it lists nothing")
	}
	feed(t, e, "3gg5ggge<space>j")
	if got := rows(e); got != ">a:5  5 a:3  3 a:1  1" {
		t.Fatalf("there is %q", got)
	}
	feed(t, e, "<down><C-x>")
	if got := rows(e); got != "a:5  5 >a:1  1" {
		t.Errorf("without one there is %q", got)
	}
	feed(t, e, "<C-v>")
	if got := at(e); got != "a:1:1" || len(e.views) != 2 {
		t.Errorf("it is at %s in %d views", got, len(e.views))
	}
	feed(t, e, "<C-i><C-i>")
	if got := at(e); got != "a:6:1" {
		t.Errorf("going forward again ends at %s", got)
	}
	feed(t, e, "<C-w>w<space>j<C-x><C-x><C-x><C-x><ret><esc>")
	if n := len(e.view.jumps.list); n != 0 {
		t.Errorf("%d are left", n)
	}
}

func TestMarks(t *testing.T) {
	project(t, "a=one\ntwo\nthree\n", "b=x\n")
	e := newTest(t, "#[|]#")
	e.Resize(100, 20)
	if err := e.Open("a"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ keys, at string }{
		{"2ggwMa", "a:2:3"},
		{"gg'a", "a:2:3"},
		{"<C-o>", "a:1:1"}, // it was a jump
		{"Onew<esc>ge'a", "a:3:3"},
		{":open b<ret>Mb'a", "a:3:3"},
		{"'b", "b:1:1"},
		{"v'a", "a:3:3"},
		{":w<ret>:bc<ret>'a", "a:3:3"},
		{"'z", "a:3:3"},
	} {
		feed(t, e, c.keys)
		if got := at(e); got != c.at {
			t.Errorf("after %s it is at %s, want %s", c.keys, got, c.at)
		}
	}
	wantError(t, e, "no mark 'z'")

	feed(t, e, "<space>m")
	if got := rows(e); got != ">a  a:3  two b  b:1  x" {
		t.Errorf("there is %q", got)
	}
	feed(t, e, "<C-x><ret>'a")
	if got := at(e); got != "b:1:1" {
		t.Errorf("it is at %s", got)
	}
	wantError(t, e, "no mark 'a'")

	// Something else changes a file while it is closed.
	feed(t, e, ":open a<ret>ggjjMcjMd:bc<ret>")
	if err := os.WriteFile("a", []byte("new\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "'c")
	if got := at(e); got != "a:2:1" {
		t.Errorf("it is at %s", got)
	}
	feed(t, e, ":bc<ret>")
	if err := os.Remove("a"); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "'c")
	if _, isErr := e.Status(); !isErr || e.view.doc.Name() != "b" {
		t.Error("it opened a file that is gone")
	}

	feed(t, e, ":new<ret>ix<esc>Me:bc!<ret>'e")
	wantError(t, e, "no mark 'e'")
}

func TestJumpsHaveALimit(t *testing.T) {
	e := newTest(t, "#[a|]#\n"+strings.Repeat("b\n", 300))
	for range 150 {
		feed(t, e, "3jMx'xgg")
		e.setSelection(e.view, e.view.sel.Transform(func(edit.Range) edit.Range { return edit.Point(2 * len(e.view.jumps.list)) }))
		feed(t, e, "<C-s>")
	}
	if j := e.view.jumps; len(j.list) > maxJumps || j.at != len(j.list) {
		t.Errorf("there are %d, at %d", len(j.list), j.at)
	}
}

func TestMarksAreKept(t *testing.T) {
	project(t, "a=one\ntwo\nthree\n", "b=x\n")
	dir := t.TempDir()
	s := start(t, dir, allOn, "a")
	feed(t, s.Editor, "jlMa")
	s.crash()

	s = start(t, dir, allOn, "b")
	feed(t, s.Editor, "'a")
	if got := at(s.Editor); got != "a:2:2" {
		t.Errorf("after a crash it is at %s", got)
	}
	feed(t, s.Editor, "ggOnew<esc>Mn:w<ret>Olost<esc>:new<ret>Ms") // the line of a is now the third
	feed(t, s.Editor, "iz<esc>:w c<ret>:q!<ret>")
	s.close()

	s = start(t, dir, allOn, "b")
	for _, c := range [][2]string{{"'n", "a:1:4"}, {"'a", "a:3:2"}, {"'s", "c:1:1"}} {
		feed(t, s.Editor, c[0])
		if got := at(s.Editor); got != c[1] {
			t.Errorf("%s goes to %s, want %s", c[0], got, c[1])
		}
	}
	feed(t, s.Editor, "<space>m<C-x><esc>") // a
	feed(t, s.Editor, ":new<ret>Mn")        // where it cannot be kept
	s.close()

	// Something else changes the file between sessions.
	s = start(t, dir, allOn, "a")
	feed(t, s.Editor, "3ggM3:q<ret>")
	s.close()
	if err := os.WriteFile("a", []byte(strings.Repeat("more\n", 50)+"two\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s = start(t, dir, allOn, "b")
	feed(t, s.Editor, "<space>m")
	if got := rows(s.Editor); got != ">3  a:3  two s  c:1  z" {
		t.Errorf("there is %q", got)
	}
	feed(t, s.Editor, "<ret>")
	if line := s.view.doc.text.Line(s.cursor(s.view)); line != 50 {
		t.Errorf("it is on line %d", line+1)
	}
	s.close()
}

// No text of a file is kept for one who does not want that.
func TestMarksWithoutText(t *testing.T) {
	project(t, "a=secret\nx\n")
	dir := t.TempDir()
	s := start(t, dir, Options{}, "a")
	feed(t, s.Editor, "llMa:q<ret>")
	s.close()
	data, err := os.ReadFile(dir + "/marks.json")
	if err != nil || strings.Contains(string(data), "secret") {
		t.Errorf("%v, %s", err, data)
	}
	s = start(t, dir, Options{}, "a")
	feed(t, s.Editor, "ge'a")
	if got := at(s.Editor); got != "a:1:3" {
		t.Errorf("it is at %s", got)
	}
	s.close()
}

func TestRemoveMark(t *testing.T) {
	project(t, "a=one\ntwo\n")
	dir := t.TempDir()
	s := start(t, dir, allOn, "a")
	feed(t, s.Editor, "MblMcMajMd") // a was set last
	for _, c := range [][2]string{
		{"k<A-m>", "mark a removed"},
		{"<A-m>", "mark c removed"},
		{"jv<A-m>", "mark d removed"},
		{"<A-m>", "there is no mark on this line"},
	} {
		feed(t, s.Editor, c[0])
		if got, _ := s.Status(); got != c[1] {
			t.Errorf("%s says %q, want %q", c[0], got, c[1])
		}
	}
	s.close()
	s = start(t, dir, allOn, "a")
	if len(s.marks) != 1 || s.marks['b'] == nil {
		t.Errorf("the next session has %v", s.marks)
	}
	s.close()
}

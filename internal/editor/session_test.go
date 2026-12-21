package editor

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/state"
)

// begin starts heka without a file.
func begin(t *testing.T, dir string) session {
	t.Helper()
	s := start(t, dir, allOn, []string{}...)
	s.KeepsSession()
	s.ShowStart()
	return s
}

// splitsOf returns what is on the screen and where the cursors are, with the keys at *.
func splitsOf(e *Editor) string {
	var add func(*split) string
	add = func(x *split) string {
		if v := x.view; v != nil {
			at := v.sel.Primary().Cursor(v.doc.text)
			line := v.doc.text.Line(at)
			s := fmt.Sprintf("%s:%d:%d", v.doc.Name(), line+1, at-v.doc.text.LineStart(line))
			if v == e.view {
				s += "*"
			}
			return s
		}
		var parts []string
		for _, n := range x.nodes {
			parts = append(parts, add(n))
		}
		if x.beside {
			return "(" + strings.Join(parts, " | ") + ")"
		}
		return "(" + strings.Join(parts, " / ") + ")"
	}
	return add(e.splits)
}

func docNames(e *Editor) string {
	var out []string
	for _, d := range e.docs {
		out = append(out, d.Name())
	}
	return strings.Join(out, " ")
}

func wantShown(t *testing.T, e *Editor, want string) {
	t.Helper()
	if got := splitsOf(e); got != want {
		t.Errorf("it shows %s, want %s", got, want)
	}
}

func startKeys(e *Editor) string {
	items, _ := e.Start()
	var sb strings.Builder
	for _, it := range items {
		sb.WriteString(it.Key)
	}
	return sb.String()
}

const threeSplits = ":open a<ret>jl:open b<ret>:vsplit c<ret>jj:hsplit a<ret>"

func TestLastSession(t *testing.T) {
	project(t, "a=one\ntwo\n", "b=x\n", "c=1\n2\n3\n", "d=x\n")
	dir := t.TempDir()
	s := begin(t, dir)
	if strings.ContainsAny(startKeys(s.Editor), "sS") {
		t.Error("there is a session before there was any")
	}
	feed(t, s.Editor, threeSplits)
	want := "(b:1:0 | (c:3:0 / a:2:1*))"
	wantShown(t, s.Editor, want)
	feed(t, s.Editor, ":qa<ret>")
	s.close()

	// A file from the shell leaves it alone.
	s = start(t, dir, allOn, "d")
	feed(t, s.Editor, ":qa<ret>")
	s.close()

	s = begin(t, dir)
	if got := startKeys(s.Editor); !strings.HasPrefix(got, "sSf") {
		t.Errorf("the menu has %s", got)
	}
	if items, chosen := s.Start(); chosen != 0 || !strings.HasPrefix(items[0].Detail, "3 files, ") {
		t.Errorf("it offers %v", items[0])
	}
	feed(t, s.Editor, "<ret>")
	wantShown(t, s.Editor, want)
	if got := docNames(s.Editor); got != "a b c" {
		t.Errorf("open are %s", got)
	}
	s.says("the last session: 3 files")
	if len(s.view.jumps.list) != 0 {
		t.Error("there are places to go back to")
	}
	feed(t, s.Editor, "<C-w>o:qa<ret>")
	s.close()

	// One that was not brought back is still there as the one before.
	s = begin(t, dir)
	feed(t, s.Editor, ":open d<ret>:qa<ret>")
	s.close()
	s = begin(t, dir)
	feed(t, s.Editor, "S")
	if got := s.picker.items; len(got) != 2 || !strings.HasPrefix(got[1], "(before)") {
		t.Fatalf("the list has %q", got)
	}
	feed(t, s.Editor, "<down><ret>")
	wantShown(t, s.Editor, "a:2:1*")
	feed(t, s.Editor, ":qa<ret>")
	s.close()
	s = begin(t, dir)
	list := s.sessions()
	if len(list) != 2 || len(list[0].Files) != 3 || filepath.Base(list[1].Files[0].Path) != "d" {
		t.Error("going back to the one before loses the last")
	}
	// Nothing open replaces nothing.
	feed(t, s.Editor, ":qa<ret>")
	s.close()
	s = begin(t, dir)
	if len(s.sessions()[0].Files) != 3 {
		t.Error("an empty session takes the place of another")
	}
	s.close()
}

func TestSessionKept(t *testing.T) {
	project(t, "a=one\ntwo\n", "b=x\n")
	dir := t.TempDir()
	s := begin(t, dir)
	if s.SessionChanged() {
		s.KeepSession()
	}
	feed(t, s.Editor, ":open a<ret>")
	if !s.SessionChanged() {
		t.Error("another file does not count")
	}
	s.KeepSession()
	feed(t, s.Editor, "j")
	if s.SessionChanged() {
		t.Error("moving about counts")
	}
	feed(t, s.Editor, ":vs<ret>")
	if !s.SessionChanged() {
		t.Error("a split does not count")
	}
	feed(t, s.Editor, "ix<esc>")
	s.KeepSession()
	s.crash()

	s = begin(t, dir)
	feed(t, s.Editor, "s")
	wantShown(t, s.Editor, "(a:2:1 | a:2:1*)")
	s.says("unsaved changes were found, see :recover in a")
	feed(t, s.Editor, ":recover<ret>")
	s.want("one\nxtwo\n", true)
	s.crash()
}

func TestNamedSessions(t *testing.T) {
	project(t, "p/.git=x\n", "p/a=one\ntwo\n", "p/b=x\n", "q/.git=x\n", "q/c=1\n2\n")
	dir := t.TempDir()
	top, _ := os.Getwd()
	t.Chdir("p")
	s := start(t, dir, allOn, "a")
	e := s.Editor
	feed(t, e, ":session foo<ret>")
	wantError(t, e, "there is no session foo: in heka, :session add foo makes one")
	feed(t, e, ":session add foo<ret>")
	s.says("kept as session foo")
	feed(t, e, "j:vsplit b<ret>:qa<ret>")
	s.close()

	// From the other project.
	t.Chdir(filepath.Join(top, "q"))
	s = start(t, dir, allOn, "c")
	e = s.Editor
	for keys, want := range map[string]string{
		":session add foo<ret>":  "has a session foo: use :session! add foo to replace it",
		":session add FOO<ret>":  "there is a session foo, and not all disks",
		":session! add FOO<ret>": "there is a session foo, and not all disks",
		":session add list<ret>": "there is a command called that",
		":session add a/b<ret>":  "has only letters",
		":session add<ret>":      "which session?",
		":session rm<ret>":       "which session?",
		":session rm nope<ret>":  "there is no session nope, only foo",
		":session nope<ret>":     "there is no session nope, only foo",
		":session foo bar<ret>":  "it is :session and a name",
	} {
		feed(t, e, keys)
		wantError(t, e, want)
	}
	feed(t, e, ":session add bar<ret>jix<esc>:session foo<ret>")
	wantError(t, e, "not written: c")
	feed(t, e, ":w<ret>:session foo<ret>")
	wantShown(t, e, "(a:2:0 | b:1:0*)")
	s.says("session foo: 2 files")
	if wd, _ := os.Getwd(); filepath.Base(wd) != "p" || filepath.Base(os.Getenv("PWD")) != "p" {
		t.Errorf("it is in %s", wd)
	}
	feed(t, e, ":session foo<ret>")
	wantError(t, e, "session foo is what is open")
	feed(t, e, ":session bar<ret>")
	wantShown(t, e, "c:2:1*")
	if got, _, _ := e.projectHere(); filepath.Base(got) != "q" {
		t.Errorf("the project is %s", got)
	}

	// Removing the one in use.
	feed(t, e, ":session rm bar<ret>:qa<ret>")
	if !e.quit {
		t.Error("it does not end")
	}
	s.close()
	s = start(t, dir, allOn, "c")
	if got := SessionList(s.sessions(), time.Unix(0, 0)); strings.Count(got, "\n") != 1 || !strings.HasPrefix(got, "foo ") {
		t.Errorf("there are\n%s", got)
	}
	if from, items := s.completeTyped(":session "[1:], nil, nil); from != 8 || !slices.Equal(items, []string{"foo", "add", "list", "rm"}) {
		t.Errorf("tab gives %d %q", from, items)
	}
	if from, items := s.completeTyped("session rm f", nil, nil); from != 11 || !slices.Equal(items, []string{"foo"}) {
		t.Errorf("tab gives %d %q", from, items)
	}
	feed(t, s.Editor, ":session! add foo<ret>")
	if list := s.sessions(); len(list) != 1 || !list[0].Here {
		t.Error("it is not replaced")
	}
	s.close()
}

func TestSessionGone(t *testing.T) {
	project(t, "p/a=one\ntwo\nthree\n", "p/b=x\n", "p/c=x\n")
	dir := t.TempDir()
	top, _ := os.Getwd()
	t.Chdir("p")
	s := start(t, dir, allOn, "a")
	feed(t, s.Editor, "j:vsplit b<ret>:hsplit c<ret>:session add foo<ret>:qa<ret>")
	s.close()

	writeTestFile(t, "a", "new\nnew\none\ntwo\nthree\n", 0o644) // the line moves
	os.Remove("c")
	s = start(t, dir, allOn, "b")
	feed(t, s.Editor, ":session foo<ret>")
	wantShown(t, s.Editor, "(a:4:0* | b:1:0)")
	s.says("session foo: 2 files, and 1 that could not be opened")
	s.close()

	t.Chdir(top)
	os.RemoveAll("p")
	s = start(t, dir, allOn)
	feed(t, s.Editor, ":session foo<ret>")
	wantError(t, s.Editor, "none of the files of session foo are there any more")
	s.close()
}

// What is no file of the user does not come back, nor does the room that it had.
func TestSessionLeavesOut(t *testing.T) {
	project(t, "a=foo\n", "b=foo\n", "bin=\x00\x01foo\n")
	dir := t.TempDir()
	s := begin(t, dir)
	e := s.Editor
	feed(t, e, ":open bin<ret>:open a<ret>:vsplit b<ret>:hsplit<ret>:new<ret>i <esc> /foo")
	until(t, e, "searched", func() bool { return !e.picker.loading && !e.picker.search.stale })
	feed(t, e, "<C-q><C-w>j")
	if !e.view.isQuicklist() {
		t.Fatal("the quicklist does not have the keys")
	}
	s.KeepSession()
	got := s.sessions()[0]
	if n := len(got.Layout.Views()); n != 2 || len(got.Files) != 3 {
		t.Errorf("it has %d views and %d files", n, len(got.Files))
	}
	feed(t, e, ":qa!<ret>")
	s.close()
	s = begin(t, dir)
	feed(t, s.Editor, "s")
	wantShown(t, s.Editor, "(a:1:0* | b:1:0)")
	if d, _ := s.docOrPath(s.docs[0].path); d.hex == nil {
		t.Error("what is not text is not in hex")
	}
	s.close()

	// A comparison leaves the file that it is about.
	s = start(t, dir, allOn, "a")
	d, now := fixedDocument("was", "a", "bar\n"), s.view.doc
	s.docs = append(s.docs, d)
	if err := s.compare(d, now); err != nil {
		t.Fatal(err)
	}
	feed(t, s.Editor, ":session add cmp<ret>")
	if list := s.sessions(); len(list[0].Layout.Views()) != 1 || len(list[0].Files) != 1 {
		t.Errorf("of a comparison it keeps %+v", list[0].Layout)
	}
	s.close()
}

func TestSessionPicker(t *testing.T) {
	project(t, "a=x\n", "b=x\n", "sub/c=x\n")
	dir := t.TempDir()
	s := start(t, dir, allOn, "a")
	e := s.Editor
	e.Resize(120, 40)
	feed(t, e, " w")
	if line, _ := e.prompt.Line(); line != "session add " {
		t.Fatalf("without any it asks %q", line)
	}
	feed(t, e, "one<ret>:vsplit b<ret>:hsplit sub/c<ret> w<A-a>two<ret> w")
	p := e.picker
	if len(p.items) != 2 || !strings.HasPrefix(p.items[0], "two  ") || p.details[0] != "open" || p.details[1] == "open" {
		t.Fatalf("the list has %q %q", p.items, p.details)
	}
	lines, _ := p.Diff()
	var got []string
	for _, l := range lines {
		got = append(got, l.Text)
	}
	text := strings.Join(got, "\n")
	for _, want := range []string{"┌", "┬", "├", "┴", "│ a:1", "│›c:1", "\nsub/c:1"} {
		if !strings.Contains(text, want) {
			t.Errorf("there is no %q in\n%s", want, text)
		}
	}
	feed(t, e, "one<C-x>")
	if len(p.items) != 1 || len(p.details) != 1 {
		t.Errorf("it is not removed: %q", p.items)
	}
	feed(t, e, "<esc>")
	if n := len(s.sessions()); n != 1 {
		t.Errorf("there are %d", n)
	}
	s.close()
}

func TestSketch(t *testing.T) {
	at := func(name string) *state.Split { return &state.Split{View: &state.Spot{Path: "/p/" + name}} }
	s := &state.Session{Root: "/p", Files: []state.Spot{{Path: "/p/a", Line: 1}, {Path: "/x/b"}},
		Layout: &state.Split{Beside: true, Parts: []*state.Split{at("fifo.sv"), {Parts: []*state.Split{at("a-long-name-of-a-file.sv"), at("日本語日本語日本語.sv")}}}}}
	want := `┌──────────────┬──────────────┐
│›fifo.sv:1    │ a-long-name-…│
│              ├──────────────┤
│              │ 日本語日本語…│
│              │              │
└──────────────┴──────────────┘

a:2
/x/b:1`
	if got := strings.Join(sketch(s, 31, 12), "\n"); got != want {
		t.Errorf("it is\n%s\nwant\n%s", got, want)
	}
	if got := sketch(s, 12, 12); len(got) != 2 {
		t.Errorf("without room it is %q", got)
	}
	for w := range 70 {
		for h := range 30 {
			sketch(s, w, h) // whatever the size
		}
	}
}

func TestWhen(t *testing.T) {
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		back time.Duration
		want string
	}{{time.Hour, "08:00"}, {10 * time.Hour, "yesterday 23:00"}, {48 * time.Hour, "30 Dec 2025"}, {-48 * time.Hour, "3 Jan 09:00"}} {
		if got := When(now.Add(-c.back), now); got != c.want {
			t.Errorf("%v ago is %s, want %s", c.back, got, c.want)
		}
	}
}

// Whatever the splits, they come back as they were.
func TestSessionAtRandom(t *testing.T) {
	var files []string
	for i := range 6 {
		files = append(files, fmt.Sprintf("f%d=%s", i, strings.Repeat(fmt.Sprintf("line of %d\n", i), 60)))
	}
	project(t, files...)
	dir := t.TempDir()
	for seed := range uint64(30) {
		r := rand.New(rand.NewPCG(seed, 1))
		s := begin(t, dir)
		s.Resize(200, 80)
		feed(t, s.Editor, ":open f0<ret>")
		keys := []string{"5j", "20j", "l", "gg", "<C-w>j", "<C-w>l", "<C-w>w", "<C-w>h", "<C-w>k"}
		for range 20 {
			switch n := r.IntN(10); {
			case n < 3:
				_ = s.splitView(n == 0)
			case n < 5:
				feed(t, s.Editor, fmt.Sprintf(":open f%d<ret>", r.IntN(6)))
			case n < 6 && len(s.views) > 1:
				feed(t, s.Editor, "<C-w>q")
			default:
				feed(t, s.Editor, keys[r.IntN(len(keys))])
			}
		}
		s.settle()
		want, tops, docs := splitsOf(s.Editor), topsOf(s.Editor), docNames(s.Editor)
		feed(t, s.Editor, ":qa<ret>")
		s.close()
		s = begin(t, dir)
		s.Resize(200, 80)
		feed(t, s.Editor, "s")
		if got := splitsOf(s.Editor); got != want || docNames(s.Editor) != docs {
			t.Fatalf("seed %d: it shows\n%s\nwant\n%s", seed, got, want)
		}
		if got := topsOf(s.Editor); !slices.Equal(got, tops) {
			t.Errorf("seed %d: the first lines are %v, want %v", seed, got, tops)
		}
		s.Resize(40, 12)
		s.close()
	}
}

func topsOf(e *Editor) (out []int) {
	for _, v := range e.views {
		out = append(out, v.top)
	}
	return out
}

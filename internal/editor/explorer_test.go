package editor

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/picker"
	"github.com/jfetkotto/heka/internal/term"
)

// explorerTest has the explorer open, with all read that there is to read.
func explorerTest(t *testing.T, open ...string) *Editor {
	t.Helper()
	e := openTest(t, open...)
	e.options.Git = true
	e.options.ProjectMarkers = []string{".git"}
	e.Resize(100, 30)
	feed(t, e, " e")
	calm(t, e)
	return e
}

// calm waits until nothing is being read for the explorer, nor done by git.
func calm(t *testing.T, e *Editor) {
	t.Helper()
	until(t, e, "calm", func() bool {
		if e.gitLast != nil {
			select {
			case <-e.gitLast:
			default:
				return false
			}
		}
		if len(e.messages) > 0 || e.deleting > 0 {
			return false
		}
		for _, d := range e.explorer.dirs {
			if d.busy {
				return false
			}
		}
		for _, r := range e.explorer.repos {
			if r.busy {
				return false
			}
		}
		return true
	})
}

// explored returns what the explorer shows, with the signs and > at the cursor.
func explored(e *Editor) string {
	x := e.explorer
	at := x.doc.text.Line(e.side.sel.Primary().Cursor(x.doc.text))
	var out []string
	for i, r := range x.rows {
		s := strings.TrimPrefix(x.doc.text.Text(x.doc.text.LineStart(i), x.doc.text.LineEnd(i)), " ")
		if i == 0 {
			s = "top"
		}
		if i == at {
			s = ">" + s
		}
		for j, f := range r.signs {
			if j == 0 {
				s += " "
			}
			s += f.Text
			if f.Staged {
				s += "+"
			}
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

func wantTree(t *testing.T, e *Editor, want string) {
	t.Helper()
	checkViews(t, e)
	if got := explored(e); got != strings.Trim(want, "\n") {
		msg, _ := e.Status()
		t.Errorf("the tree is\n%s\nwant%s(it says %q)", got, want, msg)
	}
}

// comes waits for the tree to be like that by itself.
func comes(t *testing.T, e *Editor, want string) {
	t.Helper()
	want = strings.Trim(want, "\n")
	for limit := time.After(8 * time.Second); explored(e) != want; {
		select {
		case m := <-e.Messages():
			e.Handle(m)
		case <-limit:
			t.Fatalf("the tree stays\n%s\nwant\n%s", explored(e), want)
		}
	}
}

func shownNames(e *Editor) string {
	var names []string
	for _, v := range e.views {
		name := v.doc.Name()
		if v.isExplorer() {
			name = "tree"
		}
		if v == e.view {
			name = ">" + name
		}
		names = append(names, name)
	}
	return strings.Join(names, " | ")
}

func TestExplorer(t *testing.T) {
	repository(t, ".gitignore=*.o\n", "b.go=b\n", "A.go=a\n", "a.o=x\n", "src/deep/x.go=x\n", "src/y.go=y\n", "docs/n.md=n\n")
	os.Mkdir("empty", 0o755)
	e := explorerTest(t, "src/deep/x.go", "b.go")
	want := func(tree string) { t.Helper(); wantTree(t, e, tree) }
	want(`
top
▸ docs/
▸ empty/
▸ src/
  .gitignore
  A.go
>  b.go
`)
	if got := shownNames(e); got != ">tree | b.go" {
		t.Errorf("shown are %s", got)
	}
	feed(t, e, "k<ret>") // A.go
	if got := shownNames(e); got != "tree | >A.go" {
		t.Errorf("shown are %s", got)
	}
	// Back in it the cursor goes to the file, wherever that is.
	feed(t, e, ":open src/deep/x.go<ret> e")
	calm(t, e)
	want(`
top
▸ docs/
▸ empty/
▾ src/
  ▾ deep/
>      x.go
    y.go
  .gitignore
  A.go
  b.go
`)
	feed(t, e, "h")
	feed(t, e, "h")
	want(`
top
▸ docs/
▸ empty/
▾ src/
>  ▸ deep/
    y.go
  .gitignore
  A.go
  b.go
`)
	feed(t, e, "h<left>jjj.")
	calm(t, e)
	want(`
top
▸ docs/
▸ empty/
▸ src/
  .gitignore
  A.go
  a.o
>  b.go
`)
	feed(t, e, "gg/docs<ret>ll")
	calm(t, e)
	feed(t, e, "l")
	want(`
top
▾ docs/
>    n.md
▸ empty/
▸ src/
  .gitignore
  A.go
  a.o
  b.go
`)
	feed(t, e, "<C-v>")
	if got := shownNames(e); got != "tree | x.go | >docs/n.md" && got != "tree | src/deep/x.go | >docs/n.md" {
		t.Errorf("shown are %s", got)
	}
	feed(t, e, "<C-w>h<C-w>hi")
	wantError(t, e, "a creates a file")
	feed(t, e, "<esc> e")
	if e.side != nil || e.view.isExplorer() {
		t.Error("it is not hidden")
	}
	feed(t, e, ":explorer<ret>")
	calm(t, e)
	if got := explored(e); !strings.Contains(got, "a.o") || !strings.Contains(got, "▾ docs/") {
		t.Errorf("it is not as it was:\n%s", got)
	}
	feed(t, e, ":explorer<ret>")
	e.run(commands["explorer_delete"])
	wantError(t, e, "for the explorer")
	e.Resize(50, 20)
	feed(t, e, " e")
	wantError(t, e, "no room")
}

// The settings that say what is searched count here too.
func TestExplorerLeavesOut(t *testing.T) {
	project(t, "a.log=", "b=", ".hidden=", "in/gen/x=", "in/y=")
	e := openTest(t)
	e.options.Exclude, _ = picker.NewExclude([]string{"*.log", "in/gen"})
	e.Resize(100, 30)
	feed(t, e, " e")
	calm(t, e)
	feed(t, e, "jl")
	calm(t, e)
	wantTree(t, e, `
top
>▾ in/
    y
  b
`)
	feed(t, e, ".")
	calm(t, e)
	wantTree(t, e, `
top
>▾ in/
  ▸ gen/
    y
  .hidden
  a.log
  b
`)
}

func TestExplorerViews(t *testing.T) {
	project(t, "a=foo\n", "b=foo\n", "c=x\n")
	for keys, want := range map[string]string{
		"<C-w>q":                    ">c",
		":q<ret>":                   ">c",
		":bc<ret>":                  ">c",
		"<C-w>o":                    ">c",
		"<C-w>l<C-w>o":              ">c",
		":open a<ret>":              "tree | >a",
		":vsplit a<ret>":            "tree | c | >a",
		":new<ret>":                 "tree | >[scratch]",
		"gn":                        "tree | >a",
		"<C-w>l<C-w>q":              "tree | >c",
		"<C-w>l:vsplit<ret>:q<ret>": "tree | >c",
		"<C-w>w":                    "tree | >c",
		"<C-w>w<C-w>w":              ">tree | c",
	} {
		e := explorerTest(t, "a", "c")
		feed(t, e, keys)
		if got := shownNames(e); got != want || e.quit {
			t.Errorf("%s leaves %s, want %s (left: %v)", keys, got, want, e.quit)
		}
		checkViews(t, e)
	}
	e := explorerTest(t, "c")
	feed(t, e, "<C-w>l:q<ret>")
	if !e.quit {
		t.Error("it keeps heka open")
	}
	e = explorerTest(t, "c")
	feed(t, e, "<C-w>l:vsplit<ret>")
	if v := e.side; v.W != 32 || v.Gutter != 0 || e.views[1].X != 33 || e.views[1].W+e.views[2].W+1 != 67 {
		t.Errorf("the views are at %+v", e.views)
	}
	e.Resize(60, 20)
	if e.side.W != 20 {
		t.Errorf("it takes %d of 60 columns", e.side.W)
	}
}

// Whatever is done with splits, panels and the size, there is a place for everything.
func TestExplorerRandomViews(t *testing.T) {
	project(t, "a=foo\nfoo\n", "b=foo\n", "d/c=foo\n")
	e := explorerTest(t, "a", "b")
	feed(t, e, "<C-w>l /foo")
	until(t, e, "searched", func() bool { return !e.picker.loading && !e.picker.search.stale })
	feed(t, e, "<C-q>")
	keys := []string{" e", " q", "<C-w>v", "<C-w>s", "<C-w>q", "<C-w>o", "<C-w>w", "<C-w>h", "<C-w>j", "<C-w>l", "j", "k", "l", "h", "gn", "]q", ".", ":bc<ret>", "x", "gg", "<C-o>", "/a<ret>", "G", "ma"}
	r := rand.New(rand.NewPCG(1, 2))
	last := ""
	defer func() {
		if t.Failed() {
			t.Log("after", last)
		}
	}()
	for range 3000 {
		k := keys[r.IntN(len(keys))]
		last += k
		last = last[max(len(last)-60, 0):]
		feed(t, e, k)
		if r.IntN(20) == 0 {
			e.Resize(40+r.IntN(100), 5+r.IntN(40))
		}
		if r.IntN(10) == 0 {
			for len(e.messages) > 0 {
				e.Handle(<-e.messages)
			}
		}
		if e.quit {
			t.Fatal("it quits")
		}
		if len(e.fileViews()) == 0 {
			t.Fatal("no view of files is left")
		}
		checkViews(t, e)
	}
}

// The tree follows what something else does, and the cursor stays on its file.
func TestExplorerReloads(t *testing.T) {
	repository(t, "b=b\n", "d/x=x\n", "d/sub/y=y\n")
	e := explorerTest(t, "b")
	comes(t, e, "top\n▸ d/\n>  b")
	writeTestFile(t, "a", "", 0o644)
	comes(t, e, "top ●\n▸ d/\n  a ?\n>  b")
	os.Rename("a", "z")
	comes(t, e, "top ●\n▸ d/\n>  b\n  z ?")
	runGit(t, "add", "z")
	comes(t, e, "top ●\n▸ d/\n>  b\n  z A+")
	runGit(t, "commit", "-qm", "x")
	comes(t, e, "top\n▸ d/\n>  b\n  z")
	feed(t, e, "kl")
	calm(t, e)
	feed(t, e, "jl")
	comes(t, e, "top\n▾ d/\n>  ▾ sub/\n      y\n    x\n  b\n  z")
	writeTestFile(t, "d/sub/new", "", 0o644)
	comes(t, e, "top ●\n▾ d/ ●\n>  ▾ sub/ ●\n      new ?\n      y\n    x\n  b\n  z")
	os.RemoveAll("d/sub")
	comes(t, e, "top ●\n▾ d/ ●\n>  ▸ sub/ ●\n    x\n  b\n  z")
	writeTestFile(t, ".gitignore", "z2\n", 0o644)
	writeTestFile(t, "z2", "", 0o644)
	comes(t, e, "top ●\n▾ d/ ●\n>  ▸ sub/ ●\n    x\n  .gitignore ?\n  b\n  z")
	feed(t, e, "<C-w>l:w one<ret>")
	calm(t, e)
	if !strings.Contains(explored(e), "one ?") {
		t.Errorf("what heka writes does not show at once:\n%s", explored(e))
	}
	feed(t, e, ":open b<ret>ix<esc>:w<ret>")
	calm(t, e)
	if !strings.Contains(explored(e), "b M") {
		t.Errorf("a change does not show once it is written:\n%s", explored(e))
	}
}

// Git can take long to say what has changed in a repository, and there can be hundreds of them. It is
// not to be at that all the time.
func TestExplorerAsksLittle(t *testing.T) {
	repository(t, "a=a\n")
	for _, name := range []string{"w/one", "w/two"} {
		os.MkdirAll(name, 0o755)
		runGit(t, "-C", name, "init", "-q")
		writeTestFile(t, name+"/in", "1\n", 0o644)
	}
	e := explorerTest(t)
	feed(t, e, "/w<ret>l")
	comes(t, e, "top ●\n>▾ w/ ●\n  ▸ one/ ●\n  ▸ two/ ●\n  a")
	calm(t, e)
	repos := e.explorer.repos
	top, err := filepath.EvalSymlinks(e.explorer.root)
	if err != nil {
		t.Fatal(err)
	}
	asked := func(do func()) string {
		t.Helper()
		was := map[string]time.Time{}
		for path, r := range repos {
			was[path] = r.asked
		}
		do()
		calm(t, e)
		var out []string
		for path, r := range repos {
			if !r.asked.Equal(was[path]) {
				out = append(out, "top"+strings.TrimPrefix(path, top))
			}
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	if got := asked(func() { feed(t, e, "<C-w>l:open w/one/in<ret>ix<esc>:w<ret>") }); got != "top top/w/one" {
		t.Errorf("after a file was written git is asked about %q", got)
	}
	if got := asked(func() { e.Focus() }); got != "top top/w/one top/w/two" {
		t.Errorf("when the terminal is come back to git is asked about %q", got)
	}

	// What takes long has to wait, whatever comes and goes.
	repos[top].took = time.Hour
	e.explorer.watch.look(e.explorer)
	if got := asked(func() {
		writeTestFile(t, "b", "", 0o644)
		runGit(t, "add", "b")
		comes(t, e, "top ●\n>▾ w/ ●\n  ▸ one/ ●\n  ▸ two/ ●\n  a\n  b")
		time.Sleep(3 * dirWatch / 2)
	}); got != "" {
		t.Errorf("git is asked about %q, though that takes an hour", got)
	}
	repos[top].took = 0
	e.explorer.watch.look(e.explorer)
	comes(t, e, "top ●\n>▾ w/ ●\n  ▸ one/ ●\n  ▸ two/ ●\n  a\n  b A+")

	os.RemoveAll("w/one")
	os.RemoveAll("w/two")
	comes(t, e, "top ●\n>▾ w/\n  a\n  b A+")

	now := time.Now()
	for _, c := range []struct {
		took          time.Duration
		repos         int
		soonest, next time.Duration
	}{
		{10 * time.Millisecond, 1, 50 * time.Millisecond, gitSum},
		{10 * time.Millisecond, 300, 50 * time.Millisecond, time.Minute},
		{2 * time.Second, 300, 10 * time.Second, time.Minute},
		{10 * time.Second, 300, 50 * time.Second, 200 * time.Second},
	} {
		r := repoFiles{asked: now, took: c.took}
		if soonest, next := r.soonest().Sub(now), r.due(c.repos).Sub(now); soonest != c.soonest || next != c.next {
			t.Errorf("one of %d repositories, which takes %v, is asked about after %v if it changed, else after %v", c.repos, c.took, soonest, next)
		}
	}
}

func TestExplorerFiles(t *testing.T) {
	project(t, "a=a\n", "d/x=x\n", "d/y=y\n")
	e := explorerTest(t, "d/x")
	wantTree(t, e, "top\n▾ d/\n>    x\n    y\n  a")
	feed(t, e, "anew/n.go<ret>")
	calm(t, e)
	wantTree(t, e, "top\n▾ d/\n  ▾ new/\n>      n.go\n    x\n    y\n  a")
	feed(t, e, "az/<ret>")
	calm(t, e)
	if !isDir("d/new/z") {
		t.Error("no directory is made")
	}
	feed(t, e, "gga<C-u>a<ret>")
	wantError(t, e, "a exists already")
	wantFile(t, "a", "a\n")

	// The directory of an open file is renamed.
	feed(t, e, "ggjr<C-u>e<ret>")
	calm(t, e)
	wantTree(t, e, "top\n>▾ e/\n  ▾ new/\n    ▸ z/\n      n.go\n    x\n    y\n  a")
	if got := e.docs[0].Name(); got != "e/x" {
		t.Errorf("the open file is %s", got)
	}
	feed(t, e, "ger<C-u>e/new<ret>") // into it
	calm(t, e)
	wantFile(t, "e/new/a", "a\n")
	feed(t, e, "r<C-u>none/a<ret>")
	wantError(t, e, "there is no directory none")
	feed(t, e, "r<C-u>e/y<ret>")
	wantError(t, e, "e/y exists already")
	feed(t, e, "ggr")
	wantError(t, e, "the project itself")

	// Deleting asks, and only a yes counts.
	feed(t, e, "<C-w>lix<esc> ed")
	wantError(t, e, "not written")
	feed(t, e, "<C-w>lu ekkkk")
	feed(t, e, "gg/new<ret>d")
	if p := e.Picker(); p == nil || p.Title != "Delete new with 2 files in it? This cannot be undone" {
		t.Fatalf("it asks %+v", p)
	}
	for _, no := range []string{"<ret>", "d<esc>"} {
		feed(t, e, no)
		if !isDir("e/new") {
			t.Fatal("it is deleted without a yes")
		}
	}
	feed(t, e, "d<down><ret>")
	calm(t, e)
	wantTree(t, e, "top\n▾ e/\n>    x\n    y")
	feed(t, e, "xxd<down><ret>")
	calm(t, e)
	wantTree(t, e, "top\n>▾ e/")
	if e.docs[0].path != "" || shownNames(e) != ">tree | [scratch]" {
		t.Errorf("shown are %s", shownNames(e))
	}
}

// Thousands of files can be selected, such as what a program has left behind.
func TestExplorerDeleteMany(t *testing.T) {
	const files = 4000
	project(t, "keep=k\n")
	if err := os.Mkdir("d", 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range files {
		if err := os.WriteFile(fmt.Sprintf("d/f%04d", i), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e := explorerTest(t, "d/f0007", "d/f0008")
	feed(t, e, "ggj")
	began := time.Now()
	feed(t, e, fmt.Sprintf("j%dxd<down><ret><C-w>lix<esc>", files)) // the last of it while they go
	calm(t, e)
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("deleting them took %v", took)
	}
	wantError(t, e, "4000 deleted, but there are changes that are not written: d/f0008")
	if left, err := os.ReadDir("d"); err != nil || len(left) > 0 {
		t.Errorf("%d files are left (%v)", len(left), err)
	}
	wantFile(t, "keep", "k\n")
	if len(e.docs) != 1 || e.docs[0].Name() != "d/f0008" {
		t.Errorf("%d are open, the first one is %s", len(e.docs), e.docs[0].Name())
	}
}

// What is in a directory that is selected goes with that.
func TestExplorerSelectedRows(t *testing.T) {
	project(t, "a/b/c/x=x\n", "a/b/y=y\n", "a/z=z\n", "ab/x=x\n", "b=b\n")
	e := explorerTest(t, "a/b/c/x", "ab/x")
	x, r := e.explorer, rand.New(rand.NewPCG(1, 1))
	size := e.view.doc.text.Len()
	for range 2000 {
		var ranges []edit.Range
		for range 1 + r.IntN(4) {
			at := r.IntN(size)
			ranges = append(ranges, edit.Range{Anchor: at, Head: min(at+r.IntN(20), size)})
		}
		e.view.sel = edit.Select(0, ranges...)
		selected := map[int]bool{}
		for _, r := range e.view.sel.Ranges() {
			for a, b := lines(e.view.doc.text, r); a <= b; a++ {
				selected[a] = true
			}
		}
		var want []string
		for i, row := range x.rows {
			with := func(j int) bool { return selected[j] && x.rows[j].Dir && below(x.rows[j].path, row.path) }
			if selected[i] && !slices.ContainsFunc(slices.Collect(maps.Keys(selected)), with) {
				want = append(want, row.path)
			}
		}
		rows, err := e.selectedRows()
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, row := range rows {
			got = append(got, row.path)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("with lines %v selected of\n%s\nthose are %q, want %q", slices.Sorted(maps.Keys(selected)), explored(e), got, want)
		}
	}
}

func TestExplorerNames(t *testing.T) {
	project(t, "a b=", "new\nline=", "ü=", "-x=", "$HOME=")
	if err := os.Symlink("..", "up"); err != nil {
		t.Fatal(err)
	}
	os.Symlink("nowhere", "broken")
	os.Mkdir("shut", 0)
	defer os.Chmod("shut", 0o755)
	e := explorerTest(t)
	wantTree(t, e, ">top\n▸ shut/\n▸ up/\n  $HOME\n  -x\n  a b\n  broken\n  new␤line\n  ü")
	feed(t, e, "/HOME<ret>r2<ret>")
	calm(t, e)
	wantFile(t, "$HOME2", "")
	feed(t, e, "/shut<ret>l")
	calm(t, e)
	if os.Getuid() != 0 {
		wantError(t, e, "permission denied")
	}
	feed(t, e, "/broken<ret><ret>")
	wantError(t, e, "no such file")
	feed(t, e, "/up<ret>l")
	calm(t, e)
	feed(t, e, "hd<down><ret>")
	calm(t, e)
	wantFile(t, "a b", "")
	if _, err := os.Lstat("up"); err == nil {
		t.Error("the link stays")
	}
}

// A ~ is the home directory in the names that are typed there too, and no directory of that name.
func TestExplorerHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project(t, "a=a\n", "d/~/x=x\n")
	e := explorerTest(t)
	feed(t, e, "gga~/new/n<ret>")
	calm(t, e)
	wantFile(t, filepath.Join(home, "new/n"), "")
	feed(t, e, "/a<ret>r<C-u>~/new<ret>") // into it
	calm(t, e)
	wantFile(t, filepath.Join(home, "new/a"), "a\n")
	if _, err := os.Lstat("~"); err == nil {
		t.Error("there is a directory called ~ in the project")
	}
	t.Setenv("HOME", "")
	feed(t, e, "gga~/b<ret>")
	wantError(t, e, "HOME")

	// What has that name in the project is still to be reached.
	if err := os.Rename("d/~", "~"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	e = explorerTest(t, "~/x")
	feed(t, e, "ay<ret>")
	calm(t, e)
	wantFile(t, "~/y", "")
	feed(t, e, "r2<ret>")
	calm(t, e)
	wantFile(t, "~/y2", "")
}

func TestExplorerGit(t *testing.T) {
	repository(t, "both=1\n2\n3\n", "changed=1\n", "d/gone=1\n", "d/x=1\n", "away/f=1\n")
	writeTestFile(t, "both", "x\n2\n3\n", 0o644)
	runGit(t, "add", "both")
	writeTestFile(t, "both", "x\n2\ny\n", 0o644)
	writeTestFile(t, "changed", "2\n", 0o644)
	writeTestFile(t, "new", "n\n", 0o644)
	os.Remove("d/gone")
	os.RemoveAll("away")
	os.MkdirAll("nested", 0o755)
	runGit(t, "-C", "nested", "init", "-q")
	writeTestFile(t, "nested/in", "1\n", 0o644)
	e := explorerTest(t)
	feed(t, e, "/away<ret>l/d<ret>l/nested<ret>l")
	calm(t, e)
	feed(t, e, "gg")
	wantTree(t, e, `
>top ●
▾ away/ ●
    f D
▾ d/ ●
    gone D
    x
▾ nested/ ●
    in ?
  both M+M
  changed M
  new ?
`)
	staged := func(want string) {
		t.Helper()
		calm(t, e)
		if got := strings.Join(strings.Fields(runGit(t, "status", "--porcelain")), " "); got != want {
			msg, _ := e.Status()
			t.Errorf("git has %q, want %q (it says %q)", got, want, msg)
		}
	}
	feed(t, e, "/gone<ret><ret>")
	wantError(t, e, "only git still has it")
	feed(t, e, "s")
	staged("D away/f MM both M changed D d/gone ?? nested/ ?? new")
	wantStatus(t, e, "d/gone staged")
	feed(t, e, "u")
	staged("D away/f MM both M changed D d/gone ?? nested/ ?? new")
	wantStatus(t, e, "d/gone unstaged")
	feed(t, e, "ggs") // all, but not the other repository
	staged("D away/f M both M changed D d/gone A new ?? nested/")
	wantStatus(t, e, "5 files staged")
	feed(t, e, "s")
	calm(t, e)
	wantError(t, e, "nothing to stage")
	wantTree(t, e, `
>top ●
▾ away/ ●
    f D+
▾ d/ ●
    gone D+
    x
▾ nested/ ●
    in ?
  both M+
  changed M+
  new A+
`)
	feed(t, e, "/changed<ret>xxu")
	staged("D away/f M both M changed D d/gone ?? nested/ ?? new")
	wantStatus(t, e, "2 files unstaged")
	feed(t, e, "/nested<ret>s")
	staged("D away/f M both M changed D d/gone ?? nested/ ?? new")
	if got := strings.TrimSpace(runGit(t, "-C", "nested", "status", "--porcelain")); got != "A  in" {
		t.Errorf("in the other repository there is %q", got)
	}
	feed(t, e, "ju") // before its first commit
	calm(t, e)
	if got := strings.TrimSpace(runGit(t, "-C", "nested", "status", "--porcelain")); got != "?? in" {
		t.Errorf("in the other repository there is %q", got)
	}

	feed(t, e, "/new<ret>/new<ret><ret>ix<esc> es")
	calm(t, e)
	wantStatus(t, e, "new staged, but new is not written yet")
}

// What is made there is for those that the umask leaves it to, as with any other program.
func TestExplorerModes(t *testing.T) {
	defer syscall.Umask(syscall.Umask(0o002))
	project(t, "a=a\n")
	e := explorerTest(t)
	feed(t, e, "ggad/n<ret>ggae/<ret>")
	calm(t, e)
	for name, want := range map[string]fs.FileMode{"d": 0o775, "d/n": 0o664, "e": 0o775} {
		info, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s has %v, want %v", name, got, want)
		}
	}
}

func TestExplorerConflict(t *testing.T) {
	repository(t, "f=1\n")
	runGit(t, "switch", "-qc", "other")
	writeTestFile(t, "f", "2\n", 0o644)
	runGit(t, "commit", "-qam", "2")
	runGit(t, "switch", "-q", "main")
	writeTestFile(t, "f", "3\n", 0o644)
	runGit(t, "commit", "-qam", "3")
	if _, err := os.Stat(".git"); err != nil {
		t.Fatal(err)
	}
	runGitFails(t, "merge", "other")
	e := explorerTest(t)
	wantTree(t, e, ">top ●\n  f U")
	feed(t, e, "js")
	calm(t, e)
	wantError(t, e, "there still are conflicts in f")
	writeTestFile(t, "f", "4\n", 0o644)
	feed(t, e, "s")
	calm(t, e)
	wantTree(t, e, "top ●\n>  f M+")
}

func TestExplorerSession(t *testing.T) {
	project(t, "a=a\n", "b=b\n")
	e := start(t, t.TempDir(), allOn)
	e.Resize(100, 30)
	feed(t, e.Editor, ":open a<ret>:vsplit b<ret> e:session add foo<ret>")
	feed(t, e.Editor, ":q<ret>")
	list := e.sessions()
	if len(list) != 1 || len(list[0].Files) != 2 {
		t.Fatalf("the sessions are %+v", list)
	}
	for _, f := range list[0].Files {
		if filepath.Base(f.Path) != "a" && filepath.Base(f.Path) != "b" {
			t.Errorf("a session has %s", f.Path)
		}
	}
}

func BenchmarkExplorer(b *testing.B) {
	dir := b.TempDir()
	for i := range 200 {
		for j := range 50 {
			path := filepath.Join(dir, fmt.Sprint("d", i), fmt.Sprint("f", j))
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			_ = os.WriteFile(path, nil, 0o644)
		}
	}
	b.Chdir(dir)
	e := New(&fakeClipboard{}, nil, Options{})
	e.Resize(100, 30)
	e.toggleExplorer()
	for i := range 200 {
		e.explorer.open[filepath.Join(e.explorer.root, fmt.Sprint("d", i))] = true
	}
	for limit := time.After(10 * time.Second); len(e.explorer.rows) < 10_000; {
		select {
		case m := <-e.Messages():
			e.Handle(m)
		case <-limit:
			b.Fatal(len(e.explorer.rows))
		}
	}
	b.ResetTimer()
	for b.Loop() {
		e.drawExplorer()
	}
}

func TestExplorerMouse(t *testing.T) {
	project(t, "a=a\n", "d/x=x\n")
	e := explorerTest(t)
	click := func(row int) {
		t.Helper()
		e.HandleMouse(term.MouseEvent{X: 4, Y: e.side.Y + row, Action: term.MousePress, Button: term.LeftButton})
		calm(t, e)
	}
	click(1)
	wantTree(t, e, "top\n>▸ d/\n  a")
	click(1)
	wantTree(t, e, "top\n>▾ d/\n    x\n  a")
	click(2)
	click(2)
	if got := shownNames(e); got != "tree | >d/x" {
		t.Errorf("shown are %s", got)
	}
	click(2)
	if got := shownNames(e); got != ">tree | d/x" {
		t.Errorf("one click from elsewhere opens it: %s", got)
	}
}

// The servers hear of directories as well, and what they change because of that is made.
func TestExplorerServers(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n", "d/x.go=x\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	filter := `"registerOptions":{"filters":[{"pattern":{"glob":"**/*","matches":"folder"}}]}`
	var all []string
	for i, m := range []string{"willCreate", "didCreate", "willRename", "didRename", "willDelete", "didDelete"} {
		all = append(all, fmt.Sprintf(`{"id":"%d","method":"workspace/%sFiles",%s}`, i, m, filter))
	}
	serverDoes(s, "ask", "client/registerCapability", `{"registrations":[`+strings.Join(all, ",")+`]}`)
	wantAnswer(t, e, "null")
	for _, m := range []string{"willCreate", "willDelete"} {
		answer(s, "workspace/"+m+"Files", "null")
	}
	answer(s, "workspace/willRenameFiles", fmt.Sprintf(`{"changes":{%q:[%s]}}`, uriOf(t, "a.go"), textEdit(0, 0, 3, "two")))
	d, moved, made := uriOf(t, "d"), uriOf(t, "e"), uriOf(t, "new")
	feed(t, e, " e")
	calm(t, e)
	feed(t, e, "ggjr<C-u>e<ret>")
	calm(t, e)
	if got := docText(e, t, "a.go"); got != "two\n" || !isDir("e") {
		t.Errorf("a.go has %q", got)
	}
	feed(t, e, "gga<C-u>new/<ret>")
	calm(t, e)
	feed(t, e, "d<down><ret>")
	calm(t, e)
	if isDir("new") {
		t.Error("it is not deleted")
	}
	heard := map[string]json.RawMessage{}
	ask(t, s, "test/asked", nil, &heard)
	renamed := fmt.Sprintf(`{"files":[{"newUri":%q,"oldUri":%q}]}`, moved, d)
	only := fmt.Sprintf(`{"files":[{"uri":%q}]}`, made)
	for m, want := range map[string]string{"willRename": renamed, "didRename": renamed, "willCreate": only, "didCreate": only, "willDelete": only, "didDelete": only} {
		if got := string(heard["workspace/"+m+"Files"]); got != want {
			t.Errorf("of %s it hears %s, want %s", m, got, want)
		}
	}
}

// Hiding it while something is being read is not to keep that from being read later.
func TestExplorerHiddenEarly(t *testing.T) {
	repository(t, "a=a\n", "d/x=x\n")
	e := openTest(t)
	e.options.Git = true
	e.options.ProjectMarkers = []string{".git"}
	e.Resize(100, 30)
	for range 20 {
		feed(t, e, " e e")
	}
	writeTestFile(t, "a", "b\n", 0o644)
	feed(t, e, " e")
	comes(t, e, ">top ●\n▸ d/\n  a M")
}

// The keys in the guide are those there are, and the tree keeps clear of them.
func TestExplorerGuide(t *testing.T) {
	var files []string
	for i := range 40 {
		files = append(files, fmt.Sprintf("f%02d=x\n", i))
	}
	project(t, files...)
	e := explorerTest(t)
	if keys, rows := e.Guide(e.side); keys != nil || rows != 0 {
		t.Error("there is a guide that nobody asked for")
	}
	e.options.ExplorerKeys = true
	feed(t, e, "gg")
	keys, rows := e.Guide(e.side)
	if len(keys) != 12 || e.side.Rows() != e.side.H-1-rows {
		t.Fatalf("%d keys in %d rows leave %d of %d", len(keys), rows, e.side.Rows(), e.side.H)
	}
	for _, k := range keys {
		if !strings.HasPrefix(k.Keys, "space ") && explorerKeys[k.Keys] == "" {
			t.Errorf("%s does nothing", k.Keys)
		}
		if k.DocX+len(k.Doc) > e.side.W || k.Y >= rows-1 {
			t.Errorf("%+v is outside of %d columns and %d rows", k, e.side.W, rows)
		}
	}
	feed(t, e, "ge")
	if row, _ := e.side.at(e.cursor(e.side)); row >= e.side.Rows() || row < 0 {
		t.Errorf("the last file is in row %d of %d", row, e.side.Rows())
	}
	// A click on it gives the explorer the keys, and does not choose a file.
	at := e.cursor(e.side)
	feed(t, e, "<C-w>l")
	for range 2 {
		e.HandleMouse(term.MouseEvent{X: 3, Y: e.side.Y + e.side.H - 3, Button: term.LeftButton, Action: term.MousePress})
	}
	if e.view != e.side || e.cursor(e.side) != at {
		t.Error("a click on the guide does something else")
	}
	// What the key would do now is what it says.
	says := func(want string) {
		t.Helper()
		keys, _ := e.Guide(e.side)
		if !slices.ContainsFunc(keys, func(k GuideKey) bool { return k.Hint == Hint{".", want} }) {
			t.Errorf("the guide does not say %s: %v", want, keys)
		}
	}
	says("show all")
	feed(t, e, ".")
	says("show less")
	// It goes before the tree does, and nothing is left of it.
	for _, size := range [][2]int{{100, 14}, {80, 24}, {60, 30}, {61, 30}, {100, 1}} {
		e.Resize(size[0], size[1])
		keys, rows := e.Guide(e.side)
		if size[1] < 16 && rows != 0 || e.side.Rows() != max(e.side.H-1-rows, 1) {
			t.Errorf("at %v there are %d rows for the guide and %d for the tree", size, rows, e.side.Rows())
		}
		if size[0] == 80 && rows == 0 {
			t.Error("a usual terminal has no guide")
		}
		for _, k := range keys {
			if k.DocX+len(k.Doc) > e.side.W {
				t.Errorf("at %v %+v does not fit", size, k)
			}
		}
	}
}

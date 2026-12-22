package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loaded waits for all of a list.
func loaded(t *testing.T, e *Editor) {
	t.Helper()
	until(t, e, "listed", func() bool {
		return e.picker == nil || !e.picker.loading && (e.picker.search == nil || !e.picker.search.stale)
	})
}

// again reopens the last list and returns its rows, with what was typed before them.
func again(t *testing.T, e *Editor) string {
	t.Helper()
	feed(t, e, "<space>'")
	loaded(t, e)
	if e.picker == nil {
		return "no list"
	}
	rows, chosen := e.picker.Rows()
	out := e.picker.prompt.line + ":"
	for i, r := range rows {
		out += map[bool]string{true: " >", false: " "}[i == chosen] + strings.Join(strings.Fields(r.Item), " ")
	}
	return out
}

func TestReopenPicker(t *testing.T) {
	project(t, ".git/x=", "a.txt=one\ntwo\n", "b.txt=two\none two\n", "c.txt=three\n")
	e := openTest(t, "a.txt")
	e.Resize(120, 30)
	feed(t, e, "<space>'")
	wantStatus(t, e, "no list has been closed yet")
	for _, c := range []struct{ name, keys, then, want string }{
		{"files, left", "<space>ftxt", "<down><esc>", "txt: a.txt >b.txt c.txt"},
		{"and once more", "", "<esc>", "txt: a.txt >b.txt c.txt"},
		{"files, one opened", "<space>f", "<down><down><ret>", ": a.txt b.txt >c.txt"},
		{"commands are not kept", "<space>?", "<esc>", ": a.txt b.txt >c.txt"},
		{"search", "<space>/two", "<down><ret>", "two: two >two one two"},
		{"search in the quicklist", "<space>/three", "<C-q>", "three: >three"},
		{"buffers", "<space>btxt", "<esc>", ""},
	} {
		if c.keys != "" {
			feed(t, e, c.keys)
			loaded(t, e)
		}
		if e.picker == nil {
			feed(t, e, "<space>'")
			loaded(t, e)
		}
		feed(t, e, c.then)
		got := again(t, e)
		if c.want != "" && got != c.want {
			t.Errorf("%s: there is %q, want %q", c.name, got, c.want)
		}
		if c.want == "" && !strings.HasPrefix(got, "txt: ") {
			t.Errorf("%s: there is %q", c.name, got)
		}
		feed(t, e, "<esc>")
	}
}

// One that was closed before it had everything looks again.
func TestReopenUnfinished(t *testing.T) {
	project(t, ".git/x=", "a.txt=one\ntwo\n", "b.txt=two\n")
	e := openTest(t, "a.txt")
	e.Resize(120, 30)
	feed(t, e, "<space>fb<esc>")
	if got := again(t, e); got != "b: >b.txt" {
		t.Errorf("the files are %q", got)
	}
	feed(t, e, "<esc><space>/two<esc>")
	if got := again(t, e); got != "two: >two two" {
		t.Errorf("the search has %q", got)
	}
	feed(t, e, "<esc>:replace two 2<ret><esc>")
	feed(t, e, "<space>'")
	loaded(t, e)
	if e.picker == nil || len(e.picker.items) != 2 {
		t.Fatal("nothing is to be replaced")
	}
	feed(t, e, "<C-x><esc><space>'")
	if rows, _ := e.picker.Rows(); len(rows) != 2 || rows[0].Mark != "[ ] " {
		t.Errorf("what was left out is in again: %+v", rows)
	}
	feed(t, e, "<ret><space>'")
	loaded(t, e)
	if e.picker == nil || len(e.picker.items) != 1 {
		t.Error("what was replaced is still listed")
	}
}

func TestReopenAnew(t *testing.T) {
	project(t, ".git/x=", "a.txt=one\ntwo\nthree\n", "b.txt=four\n")
	e := openTest(t, "a.txt")
	e.Resize(120, 30)
	feed(t, e, "MajMbjMc<space>m<down><esc>ggOzero<esc>")
	if got := again(t, e); got != ": a a.txt:2 one >b a.txt:3 two c a.txt:4 three" {
		t.Errorf("the marks are %q", got)
	}
	feed(t, e, "<esc>:open b.txt<ret><space>b<esc>:bc<ret>")
	if got := again(t, e); got != ": >a.txt" {
		t.Errorf("the buffers are %q", got)
	}
	feed(t, e, "<esc><space>u<down><esc>")
	want := again(t, e)
	feed(t, e, "<esc>ix<esc>")
	got := again(t, e)
	if !strings.Contains(got, ">") || len(got) <= len(want) {
		t.Errorf("the changes are %q, and before %q", got, want)
	}
}

func TestReopenFollowsText(t *testing.T) {
	project(t, "go.mod=", "a.go=one two\nthree\n", "b.go=x\nyes\n", "c.go=x\n")
	e := withServers(t, testServer())
	e.Resize(120, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]

	answer(s, "textDocument/references", "["+loc(t, "a.go", 1, 0, 5)+","+loc(t, "b.go", 1, 0, 3)+"]")
	opened(t, e, "gr")
	feed(t, e, "<esc>ggOnew<esc>")
	feed(t, e, "<space>'<ret>")
	wantAt(t, e, "a.go:3:1")
	feed(t, e, "<space>'<down><ret>")
	wantAt(t, e, "b.go:2:1")
	feed(t, e, "ggOnew<esc><space>'<ret>") // opened since, and changed
	wantAt(t, e, "b.go:3:1")

	answer(s, "textDocument/documentSymbol", `[{"name":"yes","kind":12,"range":`+rng(2, 0, 3)+`,"selectionRange":`+rng(2, 0, 3)+`}]`)
	opened(t, e, "<space>s")
	feed(t, e, "<esc>ggOnew<esc><space>'<ret>")
	wantAt(t, e, "b.go:4:1")
	feed(t, e, ":bc!<ret><space>'<ret>") // it is read again, as it is on disk
	wantAt(t, e, "b.go:2:1")

	answer(s, "workspace/symbol", `[{"name":"three","kind":6,"location":`+loc(t, "a.go", 2, 0, 5)+`},{"name":"x","kind":6,"location":`+loc(t, "c.go", 0, 0, 1)+`}]`)
	feed(t, e, "<space>S")
	loaded(t, e)
	feed(t, e, "<ret>ggOnew<esc><space>'<ret>")
	wantAt(t, e, "a.go:4:1")
	feed(t, e, "<space>'<down><ret>ggOnew<esc><space>'<ret>")
	wantAt(t, e, "c.go:2:1")
}

func TestReopenCalls(t *testing.T) {
	project(t, "go.mod=", "a.go=one two\none()\n", "b.go=b\nb one()\n")
	e := withServers(t, testServer())
	e.Resize(120, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	item := func(name, file string) string {
		return `{"name":"` + name + `","kind":12,"uri":"` + uriOf(t, file) + `","range":` + rng(0, 0, 3) + `,"selectionRange":` + rng(0, 0, 3) + `}`
	}
	answer(s, "textDocument/prepareCallHierarchy", "["+item("one", "a.go")+"]")
	answer(s, "callHierarchy/incomingCalls", `[{"from":`+item("there", "b.go")+`,"fromRanges":[`+rng(1, 2, 5)+`]}]`)
	opened(t, e, "gC")
	feed(t, e, "<down><ret>ggOnew<esc><space>'")
	if got, want := treeOf(e), "▾ one|*  ▸ there"; got != want {
		t.Errorf("there is %q, want %q", got, want)
	}
	feed(t, e, "<ret>")
	wantAt(t, e, "b.go:3:3")
	// What was asked for as it was closed is asked for again, and is there once.
	feed(t, e, "<space>'<right><esc><space>'")
	loaded(t, e)
	if got, want := treeOf(e), "▾ one|*  ▾ there|    ▸ there"; got != want {
		t.Errorf("there is %q, want %q", got, want)
	}
}

func TestReopenElsewhere(t *testing.T) {
	project(t, "p/.git/x=", "p/a.txt=one\n", "p/in/b.txt=two\n", "q/.git/x=", "q/c.txt=three\n")
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, "p"))
	e := openTest(t, "a.txt")
	e.options.ProjectMarkers = []string{".git"}
	e.Resize(120, 30)
	feed(t, e, "<space>f")
	loaded(t, e)
	feed(t, e, "<esc>:cd in<ret><space>'")
	if e.picker == nil {
		t.Fatal("it is gone in the same project")
	}
	feed(t, e, "<down><ret>")
	wantAt(t, e, "b.txt:1:1")
	feed(t, e, ":cd ../../q<ret><space>'")
	wantStatus(t, e, "no list has been closed yet")
}

// The server can end while the list is closed, and also while it is open.
func TestReopenAfterServerEnded(t *testing.T) {
	project(t, "go.mod=", "a.go=one\ntwo\n")
	e := withServers(t, testServer())
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	symbols := `[{"name":"two","kind":6,"location":` + loc(t, "a.go", 1, 0, 3) + `}]`
	s := e.view.doc.servers[0]
	answer(s, "workspace/symbol", symbols)
	feed(t, e, "<space>S")
	loaded(t, e)
	feed(t, e, "<esc>")
	s.client.Notify("exit", nil)
	until(t, e, "ended", func() bool { return s.client == nil })
	until(t, e, "ready again", allReady(e))
	now := e.view.doc.servers[0]
	if now == s {
		t.Fatal("it is the same server")
	}
	answer(now, "workspace/symbol", symbols)
	feed(t, e, "<space>'t")
	loaded(t, e)
	if e.picker == nil || len(e.picker.items) != 1 || e.picker.server != now {
		t.Fatalf("the list is %+v", e.picker)
	}
	now.client.Notify("exit", nil)
	until(t, e, "ended", func() bool { return now.client == nil })
	feed(t, e, "w")
	if e.picker.note != "test has ended" || e.picker.loading || len(e.picker.items) != 0 {
		t.Errorf("the note is %q", e.picker.note)
	}
}

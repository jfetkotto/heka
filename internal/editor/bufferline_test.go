package editor

import (
	"slices"
	"strings"
	"testing"
)

func tabs(e *Editor) string {
	var out []string
	for _, tab := range e.Tabs() {
		if tab.Active {
			tab.Name = ">" + tab.Name
		}
		out = append(out, tab.Name)
	}
	return strings.Join(out, " ")
}

func TestTabs(t *testing.T) {
	project(t, "a.go=A", "x/main.go=B", "y/main.go=C")
	e := newTest(t, "#[x|]#")
	e.options.Tabs = TabsMultiple
	e.Resize(80, 20)
	if got := tabs(e); got != "" || e.view.Y != 0 || e.view.H != 20 {
		t.Errorf("with one document there is %q above a view at %d", got, e.view.Y)
	}
	for _, c := range [][2]string{
		{":open a.go<ret>", "[scratch] >a.go"},
		{":open x/main.go<ret>", "[scratch] a.go >main.go"},
		{":open y/main.go<ret>", "[scratch] a.go x/main.go >y/main.go"},
		{"gp", "[scratch] a.go >x/main.go y/main.go"},
		{":bc<ret>", "[scratch] a.go >main.go"},
	} {
		feed(t, e, c[0])
		if got := tabs(e); got != c[1] || e.view.Y != 1 || e.view.H != 19 {
			t.Errorf("after %s there is %q above a view at %d, want %q", c[0], got, e.view.Y, c[1])
		}
	}

	e.PressTab(e.docs[1])
	if got := tabs(e); got != "[scratch] >a.go main.go" {
		t.Errorf("after a click there is %q", got)
	}
	feed(t, e, ":")
	e.PressTab(e.docs[0])
	if e.view.doc != e.docs[1] {
		t.Error("a click takes the document away from under the prompt")
	}
	feed(t, e, "<esc>")

	e.Resize(80, minTabsHeight-1)
	if got := tabs(e); got != "" || e.view.Y != 0 {
		t.Errorf("without room there is %q", got)
	}
	e.Resize(80, 20)
	e.options.Tabs = TabsNever
	if got := tabs(e); got != "" {
		t.Errorf("there is %q when there should never be", got)
	}
	feed(t, e, ":bc!<ret>:bc!<ret>:bc!<ret>")
	e.options.Tabs = TabsAlways
	if got := len(e.Tabs()); got != 1 {
		t.Errorf("there are %d tabs, want 1 always", got)
	}
}

// A click on a tab ends what was asked about the file that was in view: the prompt for a new name
// would be over another one.
func TestPressTabWhileAsking(t *testing.T) {
	project(t, "go.mod=", "a.go=one two\n", "b.go=x\n")
	e := withServers(t, testServer())
	e.options.Tabs = TabsMultiple
	e.Resize(100, 30)
	feed(t, e, ":open b.go<ret>")
	b := e.view.doc
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	answer(e.view.doc.servers[0], "textDocument/prepareRename", rng(0, 0, 3))
	feed(t, e, " r")
	if e.asking.cancel == nil {
		t.Fatal("nothing is asked")
	}
	inputs := e.inputs
	e.hover = &Hover{}
	e.PressTab(b)
	if e.asking.cancel != nil || e.hover != nil || e.inputs == inputs || e.view.doc != b {
		t.Errorf("asking: %v, box: %v, %s in view", e.asking.cancel != nil, e.hover != nil, e.view.doc.Name())
	}
}

func TestShortNames(t *testing.T) {
	for _, c := range [][2]string{
		{"/a/b.go /c/d.go", "b.go d.go"},
		{"/a/b.go /c/b.go /c/d.go", "a/b.go c/b.go d.go"},
		{"/x/a/b.go /y/a/b.go /z/b.go", "x/a/b.go y/a/b.go z/b.go"},
		{"/b.go /a/b.go", "/b.go a/b.go"},
		{"/a/b /a/b", "/a/b /a/b"}, // cannot be, but must not go on for ever
	} {
		var docs []*Document
		for _, p := range strings.Fields(c[0]) {
			docs = append(docs, &Document{path: p})
		}
		if got := shortNames(docs); !slices.Equal(got, strings.Fields(c[1])) {
			t.Errorf("%s gives %q, want %s", c[0], got, c[1])
		}
	}
}

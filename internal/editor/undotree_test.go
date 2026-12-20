package editor

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

func TestUndoPicker(t *testing.T) {
	e := newTest(t, "#[x|]#\n")
	e.Resize(120, 20)
	now := time.Now()
	e.now = func() time.Time { return now }

	feed(t, e, "<space>u")
	wantError(t, e, "there have been no changes")

	feed(t, e, "ione<esc>")
	now = now.Add(2 * time.Hour)
	feed(t, e, "uitwo<esc>") // a branch beside it
	now = now.Add(5 * time.Minute)
	feed(t, e, "ithree<esc>")
	feed(t, e, "u")
	before := e.view.doc.text.String()

	feed(t, e, "<space>u")
	list := func() string {
		var out []string
		rows, chosen := e.picker.Rows()
		for i, r := range rows {
			s := fmt.Sprintf("%s%s [%s]", r.Graph, r.Item, r.Detail)
			if i == chosen {
				s = ">" + s
			}
			out = append(out, s)
		}
		return strings.Join(out, "\n")
	}
	if got, want := list(), strings.Join([]string{
		"○ +three [0s ago]",
		">● +two [here, 5m ago]",
		"│ ○ +one [2h ago]",
		"○─╯ (the beginning) []",
	}, "\n"); got != want {
		t.Errorf("the states are\n%s\nwant\n%s", got, want)
	}
	if lines, ok := e.picker.Diff(); !ok || len(lines) != 0 {
		t.Errorf("going nowhere changes %v", lines)
	}
	if v, note := e.picker.Preview(); v != nil || note != "" {
		t.Error("there is a preview as well as a difference")
	}
	feed(t, e, "<down>")
	lines, _ := e.picker.Diff()
	if got := showDiff(lines); got != "-twox\n+onex\n" {
		t.Errorf("the difference is\n%s", got)
	}

	feed(t, e, "<esc>")
	if got := e.view.doc.text.String(); got != before || e.picker != nil {
		t.Errorf("esc gives %q", got)
	}
	feed(t, e, "<space>uone<ret>") // found by what it did
	if got := e.view.doc.text.String(); got != "onex\n" {
		t.Errorf("choosing one gives %q", got)
	}
	feed(t, e, "<space>u")
	if got := list(); !strings.Contains(got, ">│ ● +one [here, 2h ago]") {
		t.Errorf("after that the states are\n%s", got)
	}
	feed(t, e, "th")
	if got := list(); strings.ContainsAny(got, "│○●") {
		t.Errorf("there are parts of branches in\n%s", got)
	}
	feed(t, e, "<esc>u")
	if got := e.view.doc.text.String(); got != "x\n" {
		t.Errorf("u after that gives %q", got)
	}
}

func TestUndoPickerShowsSaved(t *testing.T) {
	project(t, "a=x\n")
	e := newTest(t, "#[x|]#")
	e.Resize(120, 20)
	feed(t, e, ":open a<ret>ione<esc>:w<ret>itwo<esc><space>u")
	rows, _ := e.picker.Rows()
	if len(rows) != 3 || !strings.HasPrefix(rows[1].Detail, "saved") || !strings.HasPrefix(rows[0].Detail, "here") {
		t.Errorf("the states are %+v", rows)
	}
}

func TestGraph(t *testing.T) {
	for _, c := range []struct {
		parents []int // of the items, the latest first
		here    int
		want    string
	}{
		{[]int{-1}, 0, "●"},
		{[]int{1, 0, -1}, 0, "●/○/○"},
		{[]int{0, 0, 0, -1}, 1, "○/│ ●/│ │ ○/○─┴─╯"},
		{[]int{1, 0, 0, -1}, 3, "○/│ ○/○ │/●─╯"},
		// A column is used again when its branch has ended.
		{[]int{2, 1, 1, 0, -1}, 0, "●/│ ○/○ │/○─╯/○"},
		{[]int{1, 2, 0, 0, -1}, 0, "●/│ ○/│ ○/○ │/○─╯"},
		// 2 starts from 1, past the column of 3 that leads to 0.
		{[]int{1, 0, 1, 0, -1}, 0, "●/│ ○/│ │ ○/○─┼─╯/○─╯"},
	} {
		var rows []string
		for _, r := range graph(fromRoot(c.parents), c.here) {
			rows = append(rows, strings.TrimRight(r, " "))
		}
		if got := strings.Join(rows, "/"); got != c.want {
			t.Errorf("%v gives %s, want %s", c.parents, got, c.want)
		}
	}
}

// fromRoot makes of one parent each, counted from the root, those that graph wants.
func fromRoot(parents []int) [][]int {
	out := make([][]int, len(parents))
	for i, p := range parents {
		if p >= 0 {
			out[i] = []int{len(parents) - 1 - p}
		}
	}
	return out
}

func TestGraphMerges(t *testing.T) {
	for _, c := range []struct {
		parents [][]int
		want    string
	}{
		{[][]int{{1, 2}, {3}, {3}, {}}, "●─╮/○ │/│ ○/○─╯"},
		{[][]int{{2, 1}, {2}, {4, 3}, {4}, {}}, "●─╮/│ ○/○─┤/│ ○/○─╯"}, // one branch after another
		{[][]int{{3}, {3, 2}, {3}, {}}, "●/│ ○─╮/│ │ ○/○─┴─╯"},
		{[][]int{{2}, {3, 2}, {3}, {}}, "●/├─○/○ │/○─╯"}, // of one that is there already
		{[][]int{{1, 2, 3}, {4}, {4}, {4}, {}}, "●─┬─╮/○ │ │/│ ○ │/│ │ ○/○─┴─╯"},
		{[][]int{{}, {2}, {}}, "●/○/○"}, // nothing in common
	} {
		var rows []string
		for _, r := range graph(c.parents, 0) {
			rows = append(rows, strings.TrimRight(r, " "))
		}
		if got := strings.Join(rows, "/"); got != c.want {
			t.Errorf("%v gives %s, want %s", c.parents, got, c.want)
		}
	}
}

func TestGist(t *testing.T) {
	for in, want := range map[string]string{
		"foo":                    "foo",
		"\n\tif x  {\n\t}\n":     "if x {…",
		"  ":                     "(space)",
		"\n  ":                   "(line break)",
		strings.Repeat("é", 999): strings.Repeat("é", 60) + "…",
	} {
		if got := gist(in); got != want {
			t.Errorf("%q gives %q, want %q", in, got, want)
		}
	}
}

func showDiff(lines []DiffLine) string {
	var out strings.Builder
	for _, l := range lines {
		out.WriteString([]string{" ", "+", "-", "~"}[l.Kind] + l.Text + "\n")
	}
	return out.String()
}

func TestDiff(t *testing.T) {
	old := text.New("1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	for _, c := range []struct {
		changes []edit.Change
		want    string
	}{
		{nil, ""},
		{[]edit.Change{{From: 8, To: 9, Text: "x"}}, "~\n 2\n 3\n 4\n-5\n+x\n 6\n 7\n 8\n"},
		{[]edit.Change{{From: 8, To: 8, Text: "x\n"}}, "~\n 2\n 3\n 4\n+x\n 5\n 6\n 7\n"},
		{[]edit.Change{{From: 0, To: 2}}, "-1\n 2\n 3\n 4\n"},
		{[]edit.Change{{From: 0, To: 1, Text: "a"}, {From: 1, To: 1, Text: "b"}}, "-1\n+ab\n 2\n 3\n 4\n"},
		{[]edit.Change{{From: 0, To: 1, Text: "a"}, {From: 16, To: 17, Text: "b"}}, "-1\n+a\n 2\n 3\n 4\n~\n 6\n 7\n 8\n-9\n+b\n"},
		{[]edit.Change{{From: 8, To: 9, Text: "5"}}, ""}, // the same again
	} {
		cs, err := edit.NewChangeSet(old.Len(), c.changes...)
		if err != nil {
			t.Fatal(err)
		}
		if got := showDiff(diffLines(old, cs)); got != c.want {
			t.Errorf("%v gives\n%swant\n%s", c.changes, got, c.want)
		}
	}
}

// Doing what a difference says to the lines of the one text gives the other.
func TestDiffIsComplete(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	pieces := []string{"", "a", "\n", "b\n", "\n\n", "a\nb", "é"}
	for range 5000 {
		var s strings.Builder
		for range r.IntN(30) {
			s.WriteString([]string{"a\n", "b\n", "\n", "ab"}[r.IntN(4)])
		}
		old := text.New(s.String() + "\n")
		var changes []edit.Change
		for at := 0; at < old.Len()-1; at++ {
			if r.IntN(8) == 0 {
				to := min(at+r.IntN(4), old.Len()-1) // the last line keeps its end
				changes = append(changes, edit.Change{From: at, To: to, Text: pieces[r.IntN(len(pieces))]})
				at = to
			}
		}
		cs, err := edit.NewChangeSet(old.Len(), changes...)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.SplitAfter(old.String(), "\n")
		var got strings.Builder
		next := 0
		d := diffLines(old, cs)
		for i, l := range d {
			switch l.Kind {
			case DiffAdded:
				// It goes before the next line that the old text had.
				if j := slices.IndexFunc(d[i:], func(l DiffLine) bool { return l.Kind == DiffSame || l.Kind == DiffRemoved }); j >= 0 {
					for ; next < d[i+j].Number; next++ {
						got.WriteString(lines[next])
					}
				}
				got.WriteString(l.Text + "\n")
			case DiffSame, DiffRemoved:
				for ; next < l.Number; next++ {
					got.WriteString(lines[next])
				}
				if l.Kind == DiffSame {
					got.WriteString(lines[next])
				}
				next++
			}
		}
		for ; next < len(lines); next++ {
			got.WriteString(lines[next])
		}
		if want := cs.Apply(old).String(); got.String() != want {
			t.Fatalf("%q with %v\ngives %q\nwant  %q\n%s", old.String(), changes, got.String(), want, showDiff(d))
		}
	}
}

func BenchmarkUndoPicker(b *testing.B) {
	var h edit.History
	doc, sel := text.New(strings.Repeat("some text of a file\n", 5000)), edit.Select(0, edit.Point(0))
	r := rand.New(rand.NewPCG(1, 2))
	for range 5000 {
		at := r.IntN(doc.Len())
		c, _ := edit.NewChangeSet(doc.Len(), edit.Change{From: at, To: at, Text: "new"})
		h.Record(time.Now(), doc, c, sel, sel)
		h.Checkpoint()
		doc = c.Apply(doc)
	}
	b.ResetTimer()
	for b.Loop() {
		if t, ok := h.To(0); ok {
			diffLines(doc, t.Changes)
		}
	}
}

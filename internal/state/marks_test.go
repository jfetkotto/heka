package state

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func names(marks []Mark) string {
	out := ""
	for _, m := range marks {
		out += fmt.Sprintf("%s:%d ", m.Name, m.Line)
	}
	return out
}

// Two sessions that run at once must not undo what the other does.
func TestMarks(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	one, two := Open(dir), Open(dir)
	defer two.Close()
	if m := one.Marks(); len(m) != 0 {
		t.Errorf("there are %v", m)
	}
	at := time.Unix(5, 7)
	a, b := Mark{Name: "a", Path: "/f", Line: 1, Set: at}, Mark{Name: "b", Path: "/f", Line: 2, Text: "é", Set: at}
	one.SetMark(a)
	one.Sync()
	two.SetMark(b)
	two.Sync()
	if got := names(one.Marks()); got != "a:1 b:2 " {
		t.Errorf("there are %s", got)
	}

	newer := Mark{Name: "a", Path: "/g", Line: 9, Set: at.Add(1)}
	two.SetMark(newer)
	two.Sync()
	a.Line = 3
	one.MoveMark(a) // is no longer the one of that name
	one.RemoveMark(a)
	b.Line = 4
	one.MoveMark(b)
	if got := names(one.Marks()); got != "b:4 a:9 " {
		t.Errorf("there are %s", got)
	}
	one.RemoveMark(newer)
	if got := one.Marks(); len(got) != 1 || got[0].Text != "é" || !got[0].Set.Equal(at) {
		t.Errorf("there are %v", got)
	}
	if err := one.Close(); err != nil {
		t.Error(err)
	}

	// A damaged file is not replaced, and said to be one.
	if err := os.WriteFile(filepath.Join(dir, "marks.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if m := two.Marks(); len(m) != 0 {
		t.Errorf("there are %v", m)
	}
	two.SetMark(a)
	two.Sync()
	if two.Err() == nil {
		t.Error("no error")
	}

	// One with nothing in it, as a full disk can leave, has nothing to lose.
	if err := os.WriteFile(filepath.Join(dir, "marks.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	two.SetMark(b)
	if got := names(two.Marks()); got != "b:4 " || two.Err() != nil {
		t.Errorf("there are %q", got)
	}
}

func TestMarksAtOnce(t *testing.T) {
	dir := t.TempDir()
	var stores []*Store
	for i := range 8 {
		s := Open(dir)
		stores = append(stores, s)
		for j := range 5 {
			s.SetMark(Mark{Name: string(rune('A' + i*5 + j)), Line: i})
		}
	}
	for _, s := range stores {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}
	s := Open(dir)
	defer s.Close()
	if n := len(s.Marks()); n != 40 {
		t.Errorf("%d of 40 marks are left", n)
	}
}

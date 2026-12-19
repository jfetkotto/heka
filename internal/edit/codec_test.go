package edit

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/text"
)

// randomHistory makes changes, and goes back and forth between them.
func randomHistory(r *rand.Rand, steps int) (History, text.Rope) {
	var h History
	t := text.New("some text\n")
	now := time.Unix(1000, 5)
	var sel Selection
	for range steps {
		var tr Transaction
		ok := true
		switch r.IntN(6) {
		case 0:
			tr, ok = h.Undo()
		case 1:
			tr, ok = h.Earlier(r.IntN(4))
		case 2:
			h.MarkSaved()
			continue
		default:
			a := r.IntN(t.Len() + 1)
			b := a + r.IntN(t.Len()-a+1)
			c, err := NewChangeSet(t.Len(), Change{a, b, "xyz漢"[:r.IntN(4)]})
			if err != nil {
				panic(err)
			}
			now = now.Add(time.Second)
			after := sel.Map(c)
			h.Record(now, t, c, sel, after)
			tr = Transaction{c, after}
			if r.IntN(2) == 0 {
				h.Checkpoint()
			}
		}
		if ok && tr.Changes.OldLen() == t.Len() {
			t, sel = tr.Changes.Apply(t), tr.Selection
		}
	}
	return h, t
}

func TestHistoryEncoding(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		h, txt := randomHistory(r, r.IntN(40))
		b := h.Append(nil)
		got, rest, err := DecodeHistory(append(b, "rest"...), txt.Len())
		if err != nil || string(rest) != "rest" {
			t.Fatalf("%v, rest %q", err, rest)
		}
		// Both must go through the same states.
		a, b2 := txt, txt
		for _, n := range []int{0, h.Len(), h.Len() / 2, h.saved} {
			x, ok1 := h.Goto(n)
			y, ok2 := got.Goto(n)
			if ok1 != ok2 {
				t.Fatalf("going to %d: %v and %v", n, ok1, ok2)
			}
			if ok1 {
				a, b2 = x.Changes.Apply(a), y.Changes.Apply(b2)
				if !x.Selection.Equal(y.Selection) {
					t.Fatal("other selections")
				}
			}
			if a.String() != b2.String() || h.Modified() != got.Modified() {
				t.Fatalf("at %d: %q and %q", n, a, b2)
			}
		}
	}
}

func TestSnapshotIsApart(t *testing.T) {
	h, txt := randomHistory(rand.New(rand.NewPCG(3, 4)), 20)
	s := h.Snapshot()
	before := string(s.Append(nil))
	c, _ := NewChangeSet(txt.Len(), Change{0, 0, "x"})
	h.Record(time.Unix(9999, 0), txt, c, Selection{}, Selection{})
	h.Undo()
	h.Earlier(5)
	if string(s.Append(nil)) != before {
		t.Error("the snapshot changed")
	}
}

// What is read back must be refused or be safe to use.
func FuzzDecodeHistory(f *testing.F) {
	for i := range 5 {
		h, txt := randomHistory(rand.New(rand.NewPCG(5, uint64(i))), 10)
		f.Add(h.Append(nil), txt.Len())
	}
	f.Fuzz(func(t *testing.T, b []byte, n int) {
		if n < 0 || n > 1000 {
			t.Skip()
		}
		h, _, err := DecodeHistory(b, n)
		if err != nil {
			return
		}
		txt := text.New(string(make([]byte, n)))
		for _, to := range []int{0, h.Len(), 0, h.Len() / 2} {
			if tr, ok := h.Goto(to); ok {
				if tr.Changes.NewLen() > 1<<20 {
					return
				}
				txt = tr.Changes.Apply(txt)
				for _, r := range tr.Selection.Ranges() {
					if r.From() < 0 || r.To() > txt.Len() {
						t.Fatal("selection outside the text")
					}
				}
			}
		}
	})
}

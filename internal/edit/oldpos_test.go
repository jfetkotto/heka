package edit

import "testing"

func TestOldPos(t *testing.T) {
	c, err := NewChangeSet(10, Change{2, 4, "xyz"}, Change{6, 6, "q"}, Change{8, 10, ""})
	if err != nil {
		t.Fatal(err)
	}
	want := []int{0, 1, 2, 2, 2, 4, 5, 6, 6, 7, 10}
	if c.NewLen() != len(want)-1 {
		t.Fatalf("new length is %d", c.NewLen())
	}
	for off, w := range want {
		if got := c.OldPos(off); got != w {
			t.Errorf("OldPos(%d) = %d, want %d", off, got, w)
		}
	}
}

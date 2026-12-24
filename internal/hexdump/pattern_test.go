package hexdump

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"
)

func TestPattern(t *testing.T) {
	data := []byte("\x7fELF\x02\x01\x01\x00\x7fELG")
	little := Layout{Group: 4, Row: 16, Little: true}
	for _, c := range []struct {
		l    Layout
		p    string
		want string
	}{
		{Default, "7f45 4c46", "[[0 4]]"},
		{Default, "7F 45 4", "[[0 3] [8 11]]"},
		{Default, "45 4. 4.", "[[1 4] [9 12]]"},
		{Default, ".2", "[[4 5]]"},
		{Default, "5 4c", "[]"}, // that is 5. and not the end of 45
		{Default, "01|47", "[[5 6] [6 7] [11 12]]"},
		{Default, "", "[]"},
		{little, "464c457f", "[[0 4]]"},
		{little, "7f45", "[]"},
		{little, "7f 45", "[[0 2] [8 10]]"},
	} {
		p, err := c.l.Pattern(c.p)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(p.All(data)); got != c.want {
			t.Errorf("%q is at %s, want %s", c.p, got, c.want)
		}
	}
	if _, err := Default.Pattern("7g"); err == nil || err.Error() != "g is not a hex digit, nor a dot for any" {
		t.Errorf("7g gives %v", err)
	}
}

// An alternative that is rare is looked for once, and not again after each match of another.
func TestPatternRare(t *testing.T) {
	data := bytes.Repeat([]byte("0123456789abcde\x00"), 1<<18)
	for _, s := range []string{"00|deadbeef", "deadbeef|00"} {
		p, err := Default.Pattern(s)
		if err != nil {
			t.Fatal(err)
		}
		began := time.Now()
		if n := len(p.All(data)); n != 1<<18 {
			t.Errorf("%s is there %d times", s, n)
		}
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("%s took %v", s, took)
		}
	}
}

func TestPatternAtRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	for range 20000 {
		data, want := randomBytes(r, r.IntN(60)), randomBytes(r, 1+r.IntN(3))
		p, err := Default.Pattern(fmt.Sprintf("%x", want))
		if err != nil {
			t.Fatal(err)
		}
		from := r.IntN(len(data) + 1)
		i := bytes.Index(data[from:], want)
		if m := p.Next(data, from); (m == nil) != (i < 0) || m != nil && m[0] != from+i {
			t.Fatalf("%x in %x from %d is at %v, want %d", want, data, from, m, i)
		}
		i = bytes.LastIndex(data[:from], want)
		if m := p.Last(data, from); (m == nil) != (i < 0) || m != nil && m[0] != i {
			t.Fatalf("%x in %x before %d is at %v, want %d", want, data, from, m, i)
		}
	}
}

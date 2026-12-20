package lsp

import "testing"

func TestColourOn(t *testing.T) {
	for _, c := range []struct {
		c       Colour
		known   bool
		r, g, b uint8
	}{
		{Colour{1, 0.5, 0, 1}, true, 255, 128, 0},
		{Colour{1, 0, 0, 0}, true, 10, 20, 30},
		{Colour{1, 0, 0, 0.5}, false, 128, 0, 0},
		{Colour{7, -1, 0, 3}, true, 255, 0, 0},
	} {
		if r, g, b := c.c.On(10, 20, 30, c.known); r != c.r || g != c.g || b != c.b {
			t.Errorf("%+v is %d %d %d", c, r, g, b)
		}
	}
}

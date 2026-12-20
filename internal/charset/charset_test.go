package charset

import (
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	for _, c := range []struct {
		data, text string
		in         Encoding
	}{
		{"", "", ASCII},
		{"plain\r\n", "plain\r\n", ASCII},
		{"5 µs", "5 µs", UTF8},
		{"5 \xb5s at 25\xb0C \x96 \x80", "5 µs at 25°C – €", Windows1252},
		{"\x81\x8d\x8f\x90\x9d", "\u0081\u008d\u008f\u0090\u009d", Windows1252},
		{"\xef\xbb\xbfa", "a", UTF8BOM},
		{"\xff\xfea\x00\r\x00\n\x00=\xd8\x00\xde", "a\r\n😀", UTF16LE},
		{"\xfe\xff\x00a\x20\xac", "a€", UTF16BE},
		{"\xff\xfea", "\xff\xfea", Windows1252}, // cut off
		{"µ and \xb5", "µ and \xb5", UTF8},      // only some is broken
		{"\x7fELF\x00\xff", "\x7fELF\x00\xff", UTF8},
	} {
		text, in := Decode(c.data)
		if c.data == "\xff\xfea" {
			c.text = "ÿþa"
		}
		if text != c.text || in != c.in {
			t.Errorf("%q: %q in %v, want %q in %v", c.data, text, in, c.text, c.in)
		}
	}
}

func TestEncodeLacks(t *testing.T) {
	_, err := Windows1252.Encode("a\nb 漢\n")
	if err == nil || !strings.HasPrefix(err.Error(), "line 2 has 漢, which is not in windows-1252") {
		t.Error(err)
	}
	if _, err = UTF16LE.Encode("a\xffb"); err == nil {
		t.Error("a broken byte has no place in UTF-16")
	}
}

func TestNamed(t *testing.T) {
	for _, n := range append([]string{"latin1", "UTF8"}, Names...) {
		if _, err := Named(n); err != nil {
			t.Error(err)
		}
	}
	if _, err := Named("ebcdic"); err == nil {
		t.Error("there is no such encoding here")
	}
}

// Nothing may be lost of a file that is only opened and written.
func FuzzRoundTrip(f *testing.F) {
	for _, s := range []string{"a", "\xff\xfea\x00", "\xfe\xff\xd8\x00", "\xef\xbb\xbf\xef\xbb\xbf", "\xb5\x80\x81", "µ\xb5", "\xff\xfe\x00\xd8"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		text, in := Decode(s)
		if out, err := in.Encode(text); err != nil || out != s {
			t.Errorf("%q became %q in %v: %v", s, out, in, err)
		}
	})
}

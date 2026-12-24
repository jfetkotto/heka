package hexdump

import (
	"bytes"
	"math/rand/v2"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func randomLayout(r *rand.Rand) Layout {
	return Layout{Group: 1 << r.IntN(4), Row: 1 + r.IntN(40), Little: r.IntN(2) == 0, Decimal: r.IntN(2) == 0, Base: uint64(r.IntN(3)) << 30}
}

func randomBytes(r *rand.Rand, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = " .:0afz\x00\xff\n"[r.IntN(10)] // what a dump could be misread by
	}
	return b
}

func (l Layout) args() []string {
	out := []string{"-g", strconv.Itoa(l.Group), "-c", strconv.Itoa(l.Row)}
	if l.Little {
		out = append([]string{"-e"}, out...)
	}
	if l.Decimal {
		out = append(out, "-d")
	}
	if l.Base != 0 {
		out = append(out, "-o", strconv.FormatUint(l.Base, 10))
	}
	return out
}

// Dumps are the same as those of the real one.
func TestAsXxd(t *testing.T) {
	if _, err := exec.LookPath("xxd"); err != nil {
		t.Skip("xxd is not installed")
	}
	r := rand.New(rand.NewPCG(1, 2))
	run := func(in string, args ...string) string {
		t.Helper()
		cmd := exec.Command("xxd", args...)
		cmd.Stdin = strings.NewReader(in)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("xxd %v: %v", args, err)
		}
		return string(out)
	}
	// Older ones, such as that of 2023, have one more space before the text with -e.
	older := strings.Contains(run("aaaaaaaaaaaaaaaa", "-e"), "   a")
	for range 150 {
		l, data := randomLayout(r), randomBytes(r, r.IntN(100))
		if l.Little && (older || l.Row < l.Group) {
			continue // a row that is shorter than a group it writes over itself
		}
		if got, want := l.Dump(0, data), run(string(data), l.args()...); got != want {
			t.Fatalf("%v of %q is\n%swant\n%s", l.args(), data, got, want)
		}
		if l = (Layout{Group: l.Group, Row: l.Row}); len(data) > 0 {
			if got := run(l.Dump(0, data), "-r", "-c", strconv.Itoa(l.Row), "-g", strconv.Itoa(l.Group)); got != string(data) {
				t.Fatalf("xxd reads %q as %q", data, got)
			}
		}
	}
}

func TestRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 5000 {
		l, data := randomLayout(r), randomBytes(r, r.IntN(100))
		s := l.Dump(0, data)
		if got, err := l.Parse(s); err != nil || !bytes.Equal(got, data) {
			t.Fatalf("%v: %q came back as %q, %v from\n%s", l.args(), data, got, err, s)
		}
		// Also in a row that is longer than the others.
		row := randomBytes(r, 1+r.IntN(2*l.Row))
		if got, err := l.Parse(string(l.AppendRow(nil, 0, row))); err != nil || !bytes.Equal(got, row) {
			t.Fatalf("%v: a row of %q came back as %q, %v", l.args(), row, got, err)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add("00000000: 7f45 4c46  .ELF\n", uint8(1), uint8(16), false)
	f.Add("       75", uint8(2), uint8(3), true)
	f.Fuzz(func(t *testing.T, s string, group, row uint8, little bool) {
		l := Layout{Group: 1 << (group % 4), Row: int(row) + 1, Little: little}
		data, err := l.Parse(s)
		if err != nil {
			return
		}
		if again, err := l.Parse(l.Dump(0, data)); err != nil || !bytes.Equal(again, data) {
			t.Errorf("%q gives %q, and then %q, %v", s, data, again, err)
		}
	})
}

func TestParse(t *testing.T) {
	l := Default
	for in, want := range map[string]string{
		"7f45 4C46":                             "\x7fELF",
		"00000010: 6162 63":                     "abc",
		"00000010: 6162  xx 6364":               "ab",
		"0010: 61 62 63\n0013: 64":              "abcd",
		"00000000: 6162  ab\r\n00000002: 63  c": "abc",
		"":                                      "",
	} {
		if got, err := l.Parse(in); err != nil || string(got) != want {
			t.Errorf("%q gives %q, %v", in, got, err)
		}
	}
	for in, want := range map[string]string{
		"61\n0g": "line 2: g is not a hex digit",
		"616":    "line 1: 616 has half a byte",
	} {
		if _, err := l.Parse(in); err == nil || err.Error() != want {
			t.Errorf("%q gives the error %v", in, err)
		}
	}
}

func TestChange(t *testing.T) {
	for in, want := range map[string]string{
		"":                 "16 bytes in twos",
		"-g4 -c 8":         "8 bytes in fours",
		"-e":               "16 bytes in fours, little-endian",
		"-e -e":            "16 bytes in twos",
		"-g 8 -e":          "16 bytes in eights, little-endian",
		"-e -g 2":          "16 bytes in twos, little-endian",
		"-d -o 0x80000000": "16 bytes in twos, decimal offsets, from 0x80000000",
		"-c1 a -d":         "1 byte to a row|a -d",
		"-- -d":            "16 bytes in twos|-d",
		"-g 3":             "a group has 1, 2, 4 or 8 bytes, and not 3",
		"-c 0":             "a row has 1 to 256 bytes, and not 0",
		"-c 999":           "a row has 1 to 256 bytes, and not 257",
		"-g":               "-g needs a number",
		"-c x":             `-c needs a number, and "x" is none`,
		"-b":               "there is no option -b",
		"-ex":              "there is no option -ex",
	} {
		l, rest, err := Default.Change(strings.Fields(in), 2)
		got := l.String()
		if len(rest) > 0 {
			got += "|" + strings.Join(rest, " ")
		}
		if err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("%q gives %q, want %q", in, got, want)
		}
	}
}

// Package hexdump shows bytes as xxd does, and reads them back. It knows the layout that a
// dump has, so unlike xxd it also reads one with little-endian groups.
package hexdump

import (
	"fmt"
	"strconv"
	"strings"
)

// Layout is how bytes are shown.
type Layout struct {
	Group   int    // bytes in a group: 1, 2, 4 or 8
	Row     int    // bytes in a row
	Little  bool   // whether a group is a little-endian number
	Decimal bool   // whether offsets are decimal
	Base    uint64 // added to the offsets
}

// MaxRow is the most bytes that a row can have, as in xxd.
const MaxRow = 256

// Default is the layout of xxd without options.
var Default = Layout{Group: 2, Row: 16}

// Check returns what is wrong with a layout.
func (l Layout) Check() error {
	switch {
	case l.Group != 1 && l.Group != 2 && l.Group != 4 && l.Group != 8:
		return fmt.Errorf("a group has 1, 2, 4 or 8 bytes, and not %d", l.Group)
	case l.Row < 1 || l.Row > MaxRow:
		return fmt.Errorf("a row has 1 to %d bytes, and not %d", MaxRow, l.Row)
	}
	return nil
}

// String describes the layout, as in "16 bytes in fours, little-endian".
func (l Layout) String() string {
	s := fmt.Sprintf("%d bytes in %s", l.Row, map[int]string{1: "ones", 2: "twos", 4: "fours", 8: "eights"}[l.Group])
	if l.Row == 1 {
		s = "1 byte to a row"
	}
	if l.Little {
		s += ", little-endian"
	}
	if l.Decimal {
		s += ", decimal offsets"
	}
	if l.Base != 0 {
		s += fmt.Sprintf(", from %#x", l.Base)
	}
	return s
}

const digits = "0123456789abcdef"

// Offset returns what a row that starts at a byte begins with, up to its first digit.
func (l Layout) Offset(at int) string {
	if l.Decimal {
		return fmt.Sprintf("%08d: ", l.Base+uint64(at))
	}
	return fmt.Sprintf("%08x: ", l.Base+uint64(at))
}

// IsOffset reports whether a row can begin with this, for some byte.
func (l Layout) IsOffset(s string) bool {
	digits, ok := strings.CutSuffix(s, ": ")
	base, format := 16, "%08x"
	if l.Decimal {
		base, format = 10, "%08d"
	}
	n, err := strconv.ParseUint(digits, base, 64)
	return ok && err == nil && fmt.Sprintf(format, n) == digits
}

// slot returns where in a row a byte is shown, as if all groups were full. That is the
// same as its place in the file but in little-endian groups.
func (l Layout) slot(i int) int {
	if !l.Little {
		return i
	}
	return i - i%l.Group + l.Group - 1 - i%l.Group
}

// HexAt returns where the digits of byte i of a row are, counted from the first digit that
// a full row has.
func (l Layout) HexAt(i int) int {
	s := l.slot(i)
	return 2*s + s/l.Group
}

// HexWidth returns how many columns the digits of a row have, which for one that is not
// full are filled up with spaces.
func (l Layout) HexWidth(n int) int {
	n = max(n, l.Row)
	if l.Little { // the last group is as wide as the others, as its first byte is at its end
		n = (n + l.Group - 1) / l.Group * l.Group
	}
	return 2*n + (n-1)/l.Group
}

// TextAt returns where byte i of a row is in its text, counted from the first digit. n is
// how many bytes the row has.
func (l Layout) TextAt(i, n int) int { return l.HexWidth(n) + 2 + i }

// AppendRow adds a row, without the end of the line.
func (l Layout) AppendRow(out []byte, at int, row []byte) []byte {
	out = append(out, l.Offset(at)...)
	start := len(out)
	for range l.HexWidth(len(row)) + 2 {
		out = append(out, ' ')
	}
	for i, b := range row {
		p := start + l.HexAt(i)
		out[p], out[p+1] = digits[b>>4], digits[b&15]
	}
	for _, b := range row {
		out = append(out, Shown(b))
	}
	return out
}

// Shown returns the character that stands for a byte in the text.
func Shown(b byte) byte {
	if b < ' ' || b > '~' {
		return '.'
	}
	return b
}

// Dump shows bytes, the first of which is at an offset. Each row has a line ending.
func (l Layout) Dump(at int, data []byte) string {
	rows := (len(data) + l.Row - 1) / l.Row
	out := make([]byte, 0, rows*(len(l.Offset(at+len(data)))+l.TextAt(l.Row, l.Row)+1))
	for len(data) > 0 {
		n := min(l.Row, len(data))
		out = append(l.AppendRow(out, at, data[:n]), '\n')
		at, data = at+n, data[n:]
	}
	return string(out)
}

// Digits reads what the digits of a row say. Spaces are between groups, which can have any
// number of bytes, as when some were typed or deleted.
func (l Layout) Digits(s string) ([]byte, error) {
	var out []byte
	for _, word := range strings.Fields(s) {
		if i := strings.IndexFunc(word, func(c rune) bool { return !IsDigit(c) }); i >= 0 {
			c, _ := strconv.Unquote(strconv.QuoteRune([]rune(word[i:])[0]))
			return nil, fmt.Errorf("%s is not a hex digit", c)
		}
		if len(word)%2 != 0 {
			return nil, fmt.Errorf("%s has half a byte", word)
		}
		from := len(out)
		for i := 0; i < len(word); i += 2 {
			out = append(out, value(word[i])<<4|value(word[i+1]))
		}
		if l.Little {
			reverse(out[from:])
		}
	}
	return out, nil
}

// IsDigit reports whether a character is a hex digit.
func IsDigit(c rune) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func value(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}

func reverse(b []byte) {
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
}

// Split returns the parts of a row: up to its first digit, the digits, and the text with
// the spaces before it. How long a row is says how many bytes it has, if it is laid out as
// here. In any other, such as one from another dump, the digits end at two spaces.
func (l Layout) Split(row string) (offset, hex, text string) {
	start := 0
	if i := strings.IndexByte(row, ':'); i > 0 && strings.IndexFunc(row[:i], func(c rune) bool { return !IsDigit(c) }) < 0 {
		if start = i + 1; start < len(row) && row[start] == ' ' {
			start++
		}
	}
	offset, rest := row[:start], row[start:]
	if n := l.count(len(rest)); n > 0 {
		w := l.HexWidth(n)
		if b, err := l.Digits(rest[:w]); err == nil && rest == string(l.AppendRow(nil, 0, b)[len(l.Offset(0)):]) {
			return offset, rest[:w], rest[w:]
		}
	}
	w := l.HexWidth(0)
	if l.Little && len(rest) > w+2 && rest[w:w+2] == "  " {
		return offset, rest[:w], rest[w:] // there can be spaces before the last group
	}
	first := len(rest) - len(strings.TrimLeft(rest, " "))
	if i := strings.Index(rest[first:], "  "); i >= 0 {
		return offset, rest[:first+i], rest[first+i:]
	}
	return offset, rest, ""
}

// count returns how many bytes a row has that is so long without its offset, or 0 if none
// is.
func (l Layout) count(length int) int {
	n := length - l.HexWidth(0) - 2
	if n <= l.Row {
		return max(n, 0)
	}
	// More than a full row has: each byte is another digit pair and a character.
	for n = l.Row + 1; l.TextAt(n, n) < length; n++ {
	}
	if l.TextAt(n, n) != length {
		return 0
	}
	return n
}

// Parse reads a dump back. Offsets and text do not count.
func (l Layout) Parse(s string) ([]byte, error) {
	out := make([]byte, 0, len(s)/4)
	for n := 1; s != ""; n++ {
		var line string
		line, s, _ = strings.Cut(s, "\n")
		_, hex, _ := l.Split(strings.TrimSuffix(line, "\r"))
		b, err := l.Digits(hex)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		out = append(out, b...)
	}
	return out, nil
}

// Options are what Change understands, with what they are for.
var Options = []struct{ Name, Doc string }{
	{"-g", "bytes in a group: 1, 2, 4 or 8"},
	{"-c", "bytes in a row"},
	{"-e", "little-endian groups"},
	{"-d", "decimal offsets"},
	{"-o", "add this to the offsets"},
}

// Change returns the layout that options make of another one, and the arguments after
// them. -e and -d turn off what is on. usual is what groups go back to without -e.
func (l Layout) Change(args []string, usual int) (Layout, []string, error) {
	grouped := false
	for len(args) > 0 && strings.HasPrefix(args[0], "-") && args[0] != "-" {
		if args[0] == "--" {
			args = args[1:]
			break
		}
		name, val := args[0], ""
		if len(name) > 2 {
			name, val = name[:2], name[2:]
		}
		switch name {
		case "-e", "-d":
			if val != "" {
				return l, nil, fmt.Errorf("there is no option %s", args[0])
			}
			args = args[1:]
			if name == "-d" {
				l.Decimal = !l.Decimal
				continue
			}
			l.Little = !l.Little
			if !grouped && l.Little {
				l.Group = 4
			} else if !grouped {
				l.Group = usual
			}
		case "-g", "-c", "-o":
			args = args[1:]
			if val == "" {
				if len(args) == 0 {
					return l, nil, fmt.Errorf("%s needs a number", name)
				}
				val, args = args[0], args[1:]
			}
			n, err := strconv.ParseUint(val, 0, 63)
			if err != nil {
				return l, nil, fmt.Errorf("%s needs a number, and %q is none", name, val)
			}
			switch name {
			case "-g":
				l.Group, grouped = int(min(n, MaxRow+1)), true
			case "-c":
				l.Row = int(min(n, MaxRow+1))
			case "-o":
				l.Base = n
			}
		default:
			return l, nil, fmt.Errorf("there is no option %s", args[0])
		}
	}
	return l, args, l.Check()
}

// Package charset turns files that are not in UTF-8 into text and back. Text in heka is
// always UTF-8, so this is only for where it comes from a file or from git, and goes there.
// What it reads it writes again byte by byte.
package charset

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Encoding is how a file has its text.
type Encoding int

const (
	// ASCII is for what is the same in most of them. It is written as UTF-8, if by then
	// there is more in it.
	ASCII Encoding = iota
	// UTF8 also stands for what is in no encoding that is known. Bytes that are not UTF-8
	// stay as they are.
	UTF8
	UTF8BOM
	UTF16LE
	UTF16BE
	// Windows1252 is what old files in western languages have, with one byte for each
	// character. Latin-1 is a part of it.
	Windows1252
)

var names = map[Encoding]string{
	ASCII: "utf-8", UTF8: "utf-8", UTF8BOM: "utf-8-bom", UTF16LE: "utf-16le", UTF16BE: "utf-16be", Windows1252: "windows-1252",
}

// Names are those that Named knows.
var Names = []string{"utf-8", "utf-8-bom", "utf-16le", "utf-16be", "windows-1252"}

func (e Encoding) String() string { return names[e] }

// Same reports whether there is no difference between two in how text is written.
func (e Encoding) Same(o Encoding) bool { return e.String() == o.String() }

// Named returns the encoding with a name.
func Named(name string) (Encoding, error) {
	switch name = strings.ToLower(name); name {
	case "utf8":
		name = "utf-8"
	case "latin1", "latin-1", "iso-8859-1", "cp1252":
		name = "windows-1252"
	}
	for e := UTF8; e <= Windows1252; e++ {
		if e.String() == name {
			return e, nil
		}
	}
	return 0, fmt.Errorf("there is no encoding %q, only %s", name, strings.Join(Names, ", "))
}

const bom = "\ufeff"

// high are the characters of Windows-1252 from 0x80 to 0x9f. The five bytes that have none
// stand for the control characters with their number, as browsers have it.
var high = [32]rune{
	'€', 0x81, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0x8d, 'Ž', 0x8f,
	0x90, '‘', '’', '“', '”', '•', '–', 0x2014, '˜', '™', 'š', '›', 'œ', 0x9d, 'ž', 'Ÿ',
}

// Decode returns the text of a file, and the encoding that it seems to be in.
func Decode(data string) (string, Encoding) {
	switch {
	case strings.HasPrefix(data, bom):
		return data[len(bom):], UTF8BOM
	case strings.HasPrefix(data, "\xff\xfe"):
		if s, ok := from16(data[2:], binary.LittleEndian); ok {
			return s, UTF16LE
		}
	case strings.HasPrefix(data, "\xfe\xff"):
		if s, ok := from16(data[2:], binary.BigEndian); ok {
			return s, UTF16BE
		}
	}
	ascii := strings.IndexFunc(data, func(c rune) bool { return c >= utf8.RuneSelf }) < 0
	if ascii {
		return data, ASCII
	}
	if utf8.ValidString(data) || !oneByte(data) {
		return data, UTF8
	}
	var sb strings.Builder
	sb.Grow(len(data) + len(data)/8)
	for _, b := range []byte(data) {
		switch {
		case b >= 0x80 && b < 0xa0:
			sb.WriteRune(high[b-0x80])
		default:
			sb.WriteRune(rune(b))
		}
	}
	return sb.String(), Windows1252
}

// oneByte reports whether what is not UTF-8 in a file is likely to have a byte for each
// character. If there is UTF-8 as well, only some of it is broken, and what has control
// characters is no text.
func oneByte(data string) bool {
	for i := 0; i < len(data); {
		if b := data[i]; b < utf8.RuneSelf {
			if b < ' ' && !strings.ContainsRune("\t\n\v\f\r\x1b", rune(b)) {
				return false
			}
			i++
			continue
		}
		if _, n := utf8.DecodeRuneInString(data[i:]); n > 1 {
			return false
		}
		i++
	}
	return true
}

// from16 returns text of UTF-16, if it is whole and nothing but that.
func from16(data string, order binary.ByteOrder) (string, bool) {
	if len(data)%2 != 0 {
		return "", false
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = order.Uint16([]byte(data[2*i : 2*i+2]))
	}
	var sb strings.Builder
	sb.Grow(len(units))
	for i := 0; i < len(units); i++ {
		c := rune(units[i])
		if utf16.IsSurrogate(c) {
			if i+1 == len(units) {
				return "", false
			}
			if c = utf16.DecodeRune(c, rune(units[i+1])); c == utf8.RuneError {
				return "", false
			}
			i++
		}
		sb.WriteRune(c)
	}
	return sb.String(), true
}

// Encode returns what a file with the text has in it. It fails if the encoding lacks one of
// the characters.
func (e Encoding) Encode(s string) (string, error) {
	switch e {
	case UTF8BOM:
		return bom + s, nil
	case UTF16LE, UTF16BE:
		var order binary.AppendByteOrder = binary.LittleEndian
		if e == UTF16BE {
			order = binary.BigEndian
		}
		out := order.AppendUint16(make([]byte, 0, 2*len(s)+2), 0xfeff)
		for i, c := range s {
			if c == utf8.RuneError && !strings.HasPrefix(s[i:], "\ufffd") {
				return "", e.lacks(s, i, "a byte that is no text")
			}
			for _, u := range utf16.AppendRune(nil, c) {
				out = order.AppendUint16(out, u)
			}
		}
		return string(out), nil
	case Windows1252:
		out := make([]byte, 0, len(s))
		for i, c := range s {
			b, ok := byteOf(c)
			if !ok {
				return "", e.lacks(s, i, string(c))
			}
			out = append(out, b)
		}
		return string(out), nil
	}
	return s, nil
}

func (e Encoding) lacks(s string, at int, what string) error {
	return fmt.Errorf("line %d has %s, which is not in %s: :encoding utf-8 changes what the file is written in", strings.Count(s[:at], "\n")+1, what, e)
}

func byteOf(c rune) (byte, bool) {
	if c < 0x80 || c >= 0xa0 && c <= 0xff {
		return byte(c), true
	}
	for i, h := range high {
		if h == c {
			return byte(0x80 + i), true
		}
	}
	return 0, false
}

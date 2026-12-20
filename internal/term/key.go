package term

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
)

// Key is a key with its modifiers, in one form however the terminal reports
// it, so that keys can be compared. Shift is part of the character where
// there is one: shift and a is 'A', with no Shift in Mod.
type Key struct {
	Code rune // a character, or one of the constants below
	Mod  Mod
}

// Mod is a set of modifier keys.
type Mod uint8

const (
	Shift Mod = 1 << iota
	Alt
	Ctrl
	Super
)

// Keys that are not characters. Those that ASCII has keep its codes.
const (
	KeyTab       rune = '\t'
	KeyEnter     rune = '\r'
	KeyEscape    rune = 0x1b
	KeySpace     rune = ' '
	KeyBackspace rune = 0x7f
)

const (
	KeyUp rune = unicode.MaxRune + 1 + iota
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyDelete
	KeyF1 // KeyF1+n is F(n+1), up to F12
)

const functionKeys = 12

// keyNames are the names used in config files, the same as in Helix.
var keyNames = map[rune]string{
	KeyTab: "tab", KeyEnter: "ret", KeyEscape: "esc", KeySpace: "space", KeyBackspace: "backspace",
	KeyUp: "up", KeyDown: "down", KeyLeft: "left", KeyRight: "right", KeyHome: "home", KeyEnd: "end",
	KeyPageUp: "pageup", KeyPageDown: "pagedown", KeyInsert: "ins", KeyDelete: "del", '-': "minus",
}

var keyCodes = func() map[string]rune {
	m := map[string]rune{}
	for c, name := range keyNames {
		m[name] = c
	}
	return m
}()

var modLetters = []struct {
	mod    Mod
	prefix string
}{{Super, "D-"}, {Ctrl, "C-"}, {Alt, "A-"}, {Shift, "S-"}}

// String returns the key as config files write it, such as "w", "C-w",
// "A-ret" or "S-tab".
func (k Key) String() string {
	var sb strings.Builder
	for _, m := range modLetters {
		if k.Mod&m.mod != 0 {
			sb.WriteString(m.prefix)
		}
	}
	if name, ok := keyNames[k.Code]; ok {
		sb.WriteString(name)
	} else if k.Code >= KeyF1 && k.Code < KeyF1+functionKeys {
		fmt.Fprintf(&sb, "F%d", k.Code-KeyF1+1)
	} else {
		sb.WriteRune(k.Code)
	}
	return sb.String()
}

// ParseKey reads a key as String writes it.
func ParseKey(s string) (Key, error) {
	var k Key
	rest := s
	for found := true; found; {
		found = false
		for _, m := range modLetters {
			if r, ok := strings.CutPrefix(rest, m.prefix); ok && r != "" {
				k.Mod |= m.mod
				rest, found = r, true
			}
		}
	}
	if c, n := utf8.DecodeRuneInString(rest); n > 0 && n == len(rest) && c != utf8.RuneError && !unicode.IsControl(c) {
		k.Code = c
	} else if c, ok := keyCodes[rest]; ok {
		k.Code = c
	} else if n, err := strconv.Atoi(strings.TrimPrefix(rest, "F")); err == nil && rest[0] == 'F' && n >= 1 && n <= functionKeys {
		k.Code = KeyF1 + rune(n) - 1
	} else {
		return Key{}, fmt.Errorf("unknown key %q", s)
	}
	return k.normal(), nil
}

// normal makes shift part of the character, where there is one.
func (k Key) normal() Key {
	if k.Mod&Shift != 0 && k.Code > ' ' && k.Code <= unicode.MaxRune && k.Code != KeyBackspace {
		if up := unicode.ToUpper(k.Code); up != k.Code {
			k.Code = up
		}
		if !unicode.IsLower(k.Code) {
			k.Mod &^= Shift
		}
	}
	return k
}

// uvKeys gives our code for each of ultraviolet's that is not a character.
var uvKeys = func() map[rune]rune {
	m := map[rune]rune{
		uv.KeyTab: KeyTab, uv.KeyEnter: KeyEnter, uv.KeyEscape: KeyEscape, uv.KeySpace: KeySpace, uv.KeyBackspace: KeyBackspace,
		uv.KeyUp: KeyUp, uv.KeyDown: KeyDown, uv.KeyLeft: KeyLeft, uv.KeyRight: KeyRight,
		uv.KeyHome: KeyHome, uv.KeyEnd: KeyEnd, uv.KeyPgUp: KeyPageUp, uv.KeyPgDown: KeyPageDown,
		uv.KeyInsert: KeyInsert, uv.KeyDelete: KeyDelete, uv.KeyFind: KeyHome, uv.KeySelect: KeyEnd,
		uv.KeyKpEnter: KeyEnter, uv.KeyKpUp: KeyUp, uv.KeyKpDown: KeyDown, uv.KeyKpLeft: KeyLeft, uv.KeyKpRight: KeyRight,
		uv.KeyKpHome: KeyHome, uv.KeyKpEnd: KeyEnd, uv.KeyKpPgUp: KeyPageUp, uv.KeyKpPgDown: KeyPageDown,
		uv.KeyKpInsert: KeyInsert, uv.KeyKpDelete: KeyDelete,
	}
	for i := range rune(functionKeys) {
		m[uv.KeyF1+i] = KeyF1 + i
	}
	for i, c := range "=*+,-./0123456789" {
		m[uv.KeyKpEqual+rune(i)] = c
	}
	return m
}()

// fromUV returns the key, and the text to insert if it is one that types
// some. ok is false for keys there is no use for, such as shift by itself.
func fromUV(u uv.Key) (k Key, txt string, ok bool) {
	for to, from := range map[Mod]uv.KeyMod{Shift: uv.ModShift, Alt: uv.ModAlt | uv.ModMeta, Ctrl: uv.ModCtrl, Super: uv.ModSuper} {
		if u.Mod&from != 0 {
			k.Mod |= to
		}
	}
	if u.Text != "" && k.Mod&^Shift == 0 && u.Text != "\r" && u.Text != "\t" {
		// Typed text, which already has shift, caps lock and the layout in it.
		c, n := utf8.DecodeRuneInString(u.Text)
		if n == len(u.Text) && !unicode.IsControl(c) {
			return Key{Code: c, Mod: k.Mod & shiftOf(c)}, u.Text, true
		}
		return Key{Code: c}, u.Text, true
	}
	if c, known := uvKeys[u.Code]; known {
		k.Code = c
	} else if u.Code > 0 && u.Code <= unicode.MaxRune && !unicode.IsControl(u.Code) {
		k.Code = u.Code
		if k.Mod&Shift != 0 && u.ShiftedCode > ' ' {
			k.Code = u.ShiftedCode
			k.Mod &^= Shift
		}
	} else {
		return Key{}, "", false
	}
	k = k.normal()
	return k, "", true
}

// shiftOf says whether shift still means something with a typed character:
// only with space, which looks the same with it.
func shiftOf(c rune) Mod {
	if c == ' ' {
		return Shift
	}
	return 0
}

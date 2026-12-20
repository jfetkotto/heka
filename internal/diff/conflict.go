package diff

import "strings"

// Conflict is a place that git could not merge, as it writes that to a file: a line of
// <<<<<<<, what one side has, a line of =======, what the other has, and a line of
// >>>>>>>. In some styles what both came from is there as well, after a line of |||||||.
type Conflict struct {
	// Start, Mid and End are the lines with those marks. Base is the one before what both
	// came from, or the same as Mid if that is not there.
	Start, Base, Mid, End int
	// Ours and Theirs are what git calls the sides, after the marks.
	Ours, Theirs string
}

// HasBase reports whether it says what both sides came from.
func (c Conflict) HasBase() bool { return c.Base != c.Mid }

// Conflicts returns the conflicts in a text, in order. Only whole ones count: what looks
// like one of the marks can be text as well, such as a line below a title.
func Conflicts(s string) []Conflict {
	if !strings.HasPrefix(s, "<<<<<<<") && !strings.Contains(s, "\n<<<<<<<") {
		return nil // as in nearly every text, for which this is asked often
	}
	var out []Conflict
	c, open := Conflict{}, false
	line := -1
	for l := range strings.Lines(s) {
		line++
		// A conflict within what both came from has longer marks, and is text here.
		mark, name := markOf(l)
		switch {
		case mark == '<':
			c, open = Conflict{Start: line, Base: -1, Mid: -1, Ours: name}, true
		case !open:
		case mark == '|' && c.Base < 0 && c.Mid < 0:
			c.Base = line
		case mark == '=' && c.Mid < 0 && name == "":
			c.Mid = line
			if c.Base < 0 {
				c.Base = line
			}
		case mark == '>' && c.Mid >= 0:
			c.End, c.Theirs, open = line, name, false
			out = append(out, c)
		}
	}
	return out
}

// markOf returns which mark a line starts with, or 0, and what is after it.
func markOf(line string) (mark byte, name string) {
	const size = 7
	if len(line) < size || !strings.ContainsRune("<|=>", rune(line[0])) {
		return 0, ""
	}
	if strings.Trim(line[:size], line[:1]) != "" {
		return 0, ""
	}
	rest := strings.TrimRight(line[size:], "\r\n")
	if rest != "" && rest[0] != ' ' {
		return 0, ""
	}
	return line[0], strings.TrimSpace(rest)
}

// Marked reports whether a text has a line that starts or ends a conflict, even if it is
// not a whole one any more. Such a text is hardly what anyone wants to commit.
func Marked(s string) bool {
	if !strings.Contains(s, "<<<<<<<") && !strings.Contains(s, ">>>>>>>") {
		return false
	}
	for l := range strings.Lines(s) {
		if mark, name := markOf(l); name != "" && (mark == '<' || mark == '>') {
			return true
		}
	}
	return false
}

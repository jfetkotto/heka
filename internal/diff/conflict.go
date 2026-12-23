package diff

import (
	"cmp"
	"slices"
	"strings"
	"sync"
)

// Conflict is a place that git could not merge, as it writes that to a file: a line of
// <<<<<<<, what one side has, a line of =======, what the other has, and a line of
// >>>>>>>. In some styles what both came from is there as well, after a line of |||||||.
type Conflict struct {
	// Start, Mid and End are the lines with those marks. Base is the one before what both
	// came from, or the same as Mid if that is not there.
	Start, Base, Mid, End int
	// Ours and Theirs are what git calls the sides, after the marks.
	Ours, Theirs string
	// Unsure is set if other lines than Base and Mid could be the marks just as well: a title
	// of seven letters can be underlined with the same line. Then one side has text of the
	// other here.
	Unsure bool
}

// HasBase reports whether it says what both sides came from.
func (c Conflict) HasBase() bool { return c.Base != c.Mid }

// Unmerged is what git knows of a file that it could not merge. It is all right to know
// nothing of it.
type Unmerged struct {
	// Size is how long the marks are, or 0 if that is as usual. A file that is about
	// conflicts can have longer ones, for its text not to look like them.
	Size int
	// Ours and Theirs are the whole texts of both sides.
	Ours, Theirs string
}

// Mark returns how a conflict starts in a text of n bytes, or "" if it is too short for one:
// a file can ask for marks of any length.
func (u Unmerged) Mark(n int) string {
	size := cmp.Or(max(u.Size, 0), 7)
	if size > n {
		return ""
	}
	return strings.Repeat("<", size)
}

// Conflicts returns the conflicts in a text, in order. Only whole ones count: what looks
// like one of the marks can be text as well, such as a line below a title. Where there is
// more than one way to see it, that counts which gives both sides something that they have.
func Conflicts(s string, u Unmerged) []Conflict {
	first := u.Mark(len(s))
	if first == "" || !strings.HasPrefix(s, first) && !strings.Contains(s, "\n"+first) {
		return nil // as in nearly every text, for which this is asked often
	}
	lines := Lines(s)
	sides := sync.OnceValues(func() (string, string) { return wholeLines(u.Ours), wholeLines(u.Theirs) })
	fits := func(c Conflict) bool {
		if u.Ours == "" && u.Theirs == "" {
			return false // nothing is known of them
		}
		ours, theirs := sides()
		return has(ours, lines[c.Start+1:c.Base]) && has(theirs, lines[c.Mid+1:c.End])
	}
	var out []Conflict
	var c Conflict
	var bases, mids []int // the lines in it that could be the marks between the sides
	open := false
	for i, l := range lines {
		// A conflict within what both came from has longer marks, and is text here.
		mark, name := markOf(l, len(first))
		switch {
		case mark == '<':
			c, bases, mids, open = Conflict{Start: i, Ours: name}, nil, nil, true
		case !open:
		case mark == '|':
			bases = append(bases, i)
		case mark == '=' && name == "":
			mids = append(mids, i)
		case mark == '>' && len(mids) > 0:
			c.End, c.Theirs, open = i, name, false
			out = append(out, c.between(bases, mids, fits))
		}
	}
	return out
}

// between returns the conflict with its marks between the sides, of the lines that could be
// those. fits says whether the sides are right then.
func (c Conflict) between(bases, mids []int, fits func(Conflict) bool) Conflict {
	const most = 100 // or a text can be made to have millions
	var ways []Conflict
	for _, c.Mid = range mids {
		c.Base = c.Mid
		for _, base := range bases {
			if base < c.Mid && len(ways) < most {
				c.Base = base
				ways = append(ways, c)
			}
		}
		if c.Base == c.Mid && len(ways) < most {
			ways = append(ways, c)
		}
	}
	if len(ways) == 1 {
		return ways[0]
	}
	if i := slices.IndexFunc(ways, fits); i >= 0 && len(ways) < most && !slices.ContainsFunc(ways[i+1:], fits) {
		return ways[i]
	}
	ways[0].Unsure = true
	return ways[0]
}

// wholeLines returns a text with an end before its first line and after the last, for has to
// find no part of a line in it. Which end a line has does not count, as git can change that.
func wholeLines(s string) string { return "\n" + strings.ReplaceAll(s, "\r\n", "\n") + "\n" }

// has reports whether some lines, each with an end, are in a text from wholeLines.
func has(text string, lines []string) bool {
	return len(lines) == 0 || strings.Contains(text, strings.TrimSuffix(wholeLines(strings.Join(lines, "")), "\n"))
}

// markOf returns which mark a line starts with, or 0, and what is after it.
func markOf(line string, size int) (mark byte, name string) {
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
func Marked(s string, u Unmerged) bool {
	first := u.Mark(len(s))
	if first == "" || !strings.Contains(s, first) && !strings.Contains(s, strings.ReplaceAll(first, "<", ">")) {
		return false
	}
	for l := range strings.Lines(s) {
		if mark, name := markOf(l, len(first)); name != "" && (mark == '<' || mark == '>') {
			return true
		}
	}
	return false
}

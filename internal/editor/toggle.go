package editor

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
)

// otherWord returns the change that has the word at an offset of a line give way to the one that
// is so many further on in its list. ok is false if there is no word of a list there. Of those
// inside each other it takes the longest.
func otherWord(lists [][]string, s string, at, by int) (c edit.Change, ok bool) {
	for _, list := range lists {
		for i, word := range list {
			for from := max(at-len(word)+1, 0); from <= at && from+len(word) <= len(s); from++ {
				to := from + len(word)
				if to-from <= c.To-c.From || !strings.EqualFold(s[from:to], word) || !apartAt(s, from) || !apartAt(s, to) {
					continue
				}
				next := list[((i+by)%len(list)+len(list))%len(list)]
				c, ok = edit.Change{From: from, To: to, Text: likeCase(s[from:to], word, next)}, true
			}
		}
	}
	return c, ok
}

// apartAt reports whether a word can start or end at an offset.
func apartAt(s string, at int) bool {
	before, _ := utf8.DecodeLastRuneInString(s[:at])
	after, _ := utf8.DecodeRuneInString(s[at:])
	return at == 0 || at == len(s) || classify(before) != wordChar || classify(after) != wordChar
}

// likeCase returns next in capitals if that is how a word is written that the list has in small
// letters, or with only the first one as a capital.
func likeCase(as, word, next string) string {
	switch {
	case as == word:
	case as == strings.ToUpper(word):
		return strings.ToUpper(next)
	case as == capital(strings.ToLower(word)):
		return capital(next)
	case as == strings.ToLower(word):
		return strings.ToLower(next)
	}
	return next
}

func capital(s string) string {
	c, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(c)) + s[n:]
}

// withoutOverlap sorts changes, and leaves out those that touch what another one does already, as several
// cursors can be on one word or before one number.
func withoutOverlap(changes []edit.Change) (out []edit.Change) {
	slices.SortStableFunc(changes, func(a, b edit.Change) int { return a.From - b.From })
	for _, c := range changes {
		if n := len(out); n == 0 || c.From >= out[n-1].To {
			out = append(out, c)
		}
	}
	return out
}

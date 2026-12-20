package main

import (
	"strings"

	ts "github.com/odvcencio/gotreesitter"
)

// skip returns where what starts at i ends: a string, a comment, something in
// brackets, or a word.
func skip(s string, i int) int {
	switch s[i] {
	case '"':
		for i++; i < len(s) && s[i] != '"'; i++ {
			if s[i] == '\\' {
				i++
			}
		}
		return min(i+1, len(s))
	case ';':
		for i < len(s) && s[i] != '\n' {
			i++
		}
		return i
	case '(', '[':
		for i++; i < len(s) && s[i] != ')' && s[i] != ']'; {
			i = skip(s, i)
		}
		return min(i+1, len(s))
	case ' ', '\t', '\n', '\r', ')', ']', '+', '*', '?':
		return i + 1
	}
	from := i
	for i < len(s) && !strings.ContainsRune(" \t\r\n()[]\";", rune(s[i])) {
		i++
	}
	return max(i, from+1)
}

// patterns returns the patterns of a query, each with the captures after it, and
// without comments.
func patterns(s string) (out []string) {
	open := false // whether what follows can be a part of the last one
	for i := 0; i < len(s); {
		j := skip(s, i)
		word := s[i:j]
		switch c := s[i]; {
		case c == ';' || strings.TrimSpace(word) == "":
		case open && strings.ContainsRune("+*?", rune(c)):
			out[len(out)-1] += word
		case open && c == '@':
			out[len(out)-1] += " " + word
		default:
			out = append(out, uncommented(word))
			open = true
		}
		i = j
	}
	return out
}

func uncommented(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); {
		j := i + 1
		if s[i] == '"' || s[i] == ';' {
			j = skip(s, i)
		}
		if s[i] != ';' {
			sb.WriteString(s[i:j])
		}
		i = j
	}
	var lines []string
	for line := range strings.SplitSeq(sb.String(), "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, strings.TrimRight(line, " \t\r"))
		}
	}
	return strings.Join(lines, "\n")
}

func fits(src string, lang *ts.Language) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_, err := ts.NewQuery(src, lang)
	return err == nil
}

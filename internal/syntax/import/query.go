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

// mend returns a pattern that fits the grammar, or "". Of several things that can
// be in a place, those that the grammar does not have are left out.
func mend(p string, lang *ts.Language) string {
	if fits(p, lang) {
		return p
	}
	if q := choose(p, lang); q != p && fits(q, lang) {
		return q
	}
	return ""
}

// choose leaves out what does not fit of each [ ] in a pattern.
func choose(p string, lang *ts.Language) string {
	var sb strings.Builder
	for i := 0; i < len(p); {
		j := i + 1
		switch p[i] {
		case '"':
			j = skip(p, i)
		case '[':
			j = skip(p, i)
			var kept []string
			for _, q := range patterns(p[i+1 : j-1]) {
				q = choose(q, lang)
				if fits(q, lang) {
					kept = append(kept, q)
				}
			}
			sb.WriteString("[" + strings.Join(kept, " ") + "]")
			i = j
			continue
		}
		sb.WriteString(p[i:j])
		i = j
	}
	return sb.String()
}

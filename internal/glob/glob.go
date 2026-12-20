// Package glob reads patterns for paths.
package glob

import (
	"fmt"
	"regexp"
	"strings"
)

// Compile reads a pattern as the protocol has them: * and ? stay within a
// name, ** does not, {a,b} is either, and [a-z] one of some characters.
func Compile(pattern string, fold bool) (*regexp.Regexp, error) {
	var out strings.Builder
	if fold {
		out.WriteString("(?i)")
	}
	out.WriteString("^(?:")
	depth := 0
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '*':
			if !strings.HasPrefix(pattern[i:], "**") {
				out.WriteString("[^/]*")
				break
			}
			i++
			if strings.HasPrefix(pattern[i+1:], "/") {
				i++
				out.WriteString("(?:.*/)?") // which can be no directory at all
			} else {
				out.WriteString(".*")
			}
		case '?':
			out.WriteString("[^/]")
		case '{':
			depth++
			out.WriteString("(?:")
		case '}':
			if depth == 0 {
				out.WriteString(`\}`)
				break
			}
			depth--
			out.WriteString(")")
		case ',':
			if depth > 0 {
				out.WriteString("|")
			} else {
				out.WriteString(",")
			}
		case '[':
			end := strings.IndexByte(pattern[i+1:], ']')
			if end <= 0 {
				out.WriteString(`\[`)
				break
			}
			set := pattern[i+1 : i+1+end]
			i += 1 + end
			not := ""
			if set[0] == '!' || set[0] == '^' {
				not, set = "^/", set[1:]
			}
			out.WriteString("[" + not + strings.NewReplacer(`\`, `\\`, "[", `\[`, "^", `\^`).Replace(set) + "]")
		default:
			if c >= 0x80 {
				out.WriteByte(c) // a part of a character
			} else {
				out.WriteString(regexp.QuoteMeta(string(c)))
			}
		}
	}
	if depth > 0 {
		return nil, fmt.Errorf("a { is not closed in %q", pattern)
	}
	out.WriteString(")$")
	return regexp.Compile(out.String())
}

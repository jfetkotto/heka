package editor

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// namingStyle is a way to write a name of several words.
type namingStyle struct {
	key         rune
	name        string // as :naming takes it
	like        string
	between     string
	first, word func(string) string // for the first word, and for those after it
}

var namingStyles = []namingStyle{
	{'s', "snake", "snake_case", "_", strings.ToLower, strings.ToLower},
	{'c', "camel", "camelCase", "", strings.ToLower, titled},
	{'p', "pascal", "PascalCase", "", titled, titled},
	{'u', "upper", "UPPER_CASE", "_", strings.ToUpper, strings.ToUpper},
	{'k', "kebab", "kebab-case", "-", strings.ToLower, strings.ToLower},
}

func titled(s string) string { return capital(strings.ToLower(s)) }

// write puts words together. Digits would be another number without something between them.
func (n namingStyle) write(words []string) string {
	var sb strings.Builder
	for i, w := range words {
		if i == 0 {
			sb.WriteString(n.first(w))
			continue
		}
		if n.between == "" && isDigit(words[i-1][len(words[i-1])-1]) && isDigit(w[0]) {
			sb.WriteByte('_')
		}
		sb.WriteString(n.between + n.word(w))
	}
	return sb.String()
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// wordsOf returns the words that a name consists of. A capital starts one after a small letter or
// a digit, and so does the last of several if a small letter follows, as in HTTPServer.
func wordsOf(name string) (out []string) {
	for _, part := range strings.FieldsFunc(name, func(c rune) bool { return c == '_' || c == '-' }) {
		cs := []rune(part)
		from := 0
		for i := 1; i < len(cs); i++ {
			if unicode.IsUpper(cs[i]) && (!unicode.IsUpper(cs[i-1]) || i+1 < len(cs) && unicode.IsLower(cs[i+1])) {
				out = append(out, string(cs[from:i]))
				from = i
			}
		}
		out = append(out, string(cs[from:]))
	}
	return out
}

// rename writes a name in the style. The signs around it stay, as they often mean something.
func (n namingStyle) rename(name string) string {
	body := strings.Trim(name, "_-")
	if body == "" {
		return name
	}
	at := strings.Index(name, body)
	return name[:at] + n.write(wordsOf(body)) + name[at+len(body):]
}

var (
	kebabName = regexp.MustCompile(`^[\pL_][\pL\pM\pN_]*(-[\pL\pM\pN_]+)+$`)
	names     = regexp.MustCompile(`[\pL\pM\pN_]+`)
	// basedDigits is the rest of a number such as 8'hFF, which would pass for a name.
	basedDigits = regexp.MustCompile(`^[sS]?[bodhBODH][0-9a-fA-FxXzZ_]+$`)
)

// renameIn returns the changes that write the names in a part of the text in the style.
func (n namingStyle) renameIn(t text.Rope, from, to int) (out []edit.Change) {
	s := t.Text(from, to)
	found := names.FindAllStringIndex(s, -1)
	if kebabName.MatchString(s) {
		found = [][]int{{0, len(s)}} // in code it is a minus, unless it is all that is selected
	}
	for _, m := range found {
		name, at := s[m[0]:m[1]], from+m[0]
		if isDigit(name[0]) {
			continue
		}
		if at > 0 && t.Text(at-1, at) == "'" && basedDigits.MatchString(name) && (from+m[1] >= t.Len() || t.Text(from+m[1], from+m[1]+1) != "'") {
			continue
		}
		if as := n.rename(name); as != name {
			out = append(out, edit.Change{From: at, To: from + m[1], Text: as})
		}
	}
	return out
}

// changeNaming writes the selected names in another style, or those that the cursors are on.
func (e *Editor) changeNaming(n namingStyle) error {
	v, d := e.view, e.view.doc
	if d.hex != nil {
		return errNotInHex
	}
	t := d.text
	starts := map[edit.Range]int{} // of the names to be changed that only have a cursor on them
	var changes []edit.Change
	for _, r := range v.sel.Ranges() {
		from, to := r.From(), r.To()
		cursor := r.Empty() || t.NextGrapheme(from) >= to
		if cursor {
			from, to = nameAt(t, from)
		}
		renamed := n.renameIn(t, from, to)
		if cursor && len(renamed) > 0 {
			starts[r] = from
		}
		changes = append(changes, renamed...)
	}
	c, err := edit.NewChangeSet(t.Len(), withoutOverlap(changes)...)
	if err != nil {
		return err
	}
	e.apply(c, v.sel.Transform(func(r edit.Range) edit.Range {
		if from, ok := starts[r]; ok {
			return edit.Point(c.MapPos(from, edit.Before))
		}
		return directed(edit.Range{Anchor: c.MapPos(r.From(), edit.Before), Head: c.MapPos(r.To(), edit.After)}, r)
	}))
	e.mode = Normal
	return nil
}

// askNaming takes the next character for the style.
func (e *Editor) askNaming() {
	e.charHints = nil
	for _, n := range namingStyles {
		e.charHints = append(e.charHints, Hint{string(n.key), n.like})
	}
	e.onChar = func(c rune) {
		for _, n := range namingStyles {
			if n.key == c {
				e.fail(e.changeNaming(n))
				return
			}
		}
		e.fail(fmt.Errorf("there is no naming style for %q", c))
	}
}

// namingCommand is :naming.
func (e *Editor) namingCommand(name string) error {
	var all []string
	for _, n := range namingStyles {
		if n.name == name {
			return e.changeNaming(n)
		}
		all = append(all, n.name)
	}
	return fmt.Errorf("the naming styles are %s", strings.Join(all, ", "))
}

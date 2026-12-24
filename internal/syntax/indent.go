package syntax

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/text"
)

// Indentation is worked out from the words and brackets of the lines, not from
// the tree: while code is being typed it mostly does not parse, and what is
// missing is just what the indentation depends on.

// layout is how the text of a language is laid out.
type layout struct {
	comment      string // what starts a comment that runs to the end of the line
	blockComment [2]string
	quotes       string // what text in a line can be between
	pairs        string // quotes that are typed in twos, if not the same
	brackets     string // those that indent what is in them, as pairs
	// opens and closes are the words that do as brackets do.
	opens, closes []string
	// unless has words after which, on the same line, the others in opens do
	// not start anything. always has those that do all the same.
	unless, always []string
	// commands is set if such words only count where a command can start, and commandComment if a
	// comment does: elsewhere in Tcl a # is one as any other, as in the name of a colour.
	commands, commandComment bool
	// cases is set if lines that start with case or default, and end with a
	// colon, indent what is after them.
	cases bool
	// colons is set if a line that ends with a colon does.
	colons bool
	// keys is set if a word with a colon after it is only a name, as in do: x.
	keys bool
}

var layouts = map[string]*layout{
	"go": {comment: "//", blockComment: [2]string{"/*", "*/"}, quotes: "\"`'", brackets: "(){}[]", cases: true},
	"systemverilog": {
		comment: "//", blockComment: [2]string{"/*", "*/"}, quotes: "\"", brackets: "(){}[]",
		opens: strings.Fields(`begin module macromodule interface program package class function task generate
			case casez casex randcase fork covergroup property sequence randsequence clocking specify checker config primitive table`),
		closes: strings.Fields(`end endmodule endinterface endprogram endpackage endclass endfunction endtask endgenerate
			endcase join join_any join_none endgroup endproperty endsequence endclocking endspecify endchecker endconfig
			endprimitive endtable`),
		unless: strings.Fields("typedef extern pure import export assert assume cover restrict expect disable wait modport"),
		always: []string{"begin"},
	},
	"toml": {comment: "#", quotes: "\"'", brackets: "{}[]"},
	"yaml": {comment: "#", quotes: "\"'", brackets: "{}[]", colons: true},
	"json": {comment: "//", blockComment: [2]string{"/*", "*/"}, quotes: "\"", brackets: "{}[]"},
	"tcl":  {comment: "#", quotes: "\"", brackets: "{}[]", commandComment: true},
	"bash": {comment: "#", quotes: "\"'", pairs: "\"'`", brackets: "{}", commands: true,
		opens: strings.Fields("then do else case"), closes: strings.Fields("fi done else elif esac")},
	"markdown": {pairs: "\"`", blockComment: [2]string{"<!--", "-->"}},
}

// wordLayouts are the languages of those imported where more than brackets says
// how to indent. Only words that mean nothing else are here: one that also ends
// other things, or stands after a condition, would do more harm than good.
var wordLayouts = map[string]*layout{
	"python": {colons: true}, "starlark": {colons: true}, "mojo": {colons: true}, "gdscript": {colons: true}, "nim": {colons: true},
	"lua":    {opens: strings.Fields("then do function else repeat"), closes: strings.Fields("end else elseif until")},
	"luau":   {opens: strings.Fields("then do function else repeat"), closes: strings.Fields("end else elseif until")},
	"elixir": {opens: strings.Fields("do fn else rescue catch after"), closes: strings.Fields("end else rescue catch after"), keys: true},
	"make":   {colons: true},
}

// Comment returns what goes before and after a line to make it a comment.
func (l *Language) Comment() (before, after string) {
	y := l.layout
	if y == nil {
		return "", ""
	}
	if y.comment != "" {
		return y.comment, ""
	}
	return y.blockComment[0], y.blockComment[1]
}

// BlockComment returns what a comment starts and ends with that can go over several lines.
func (l *Language) BlockComment() (before, after string) {
	if l.layout == nil {
		return "", ""
	}
	return l.layout.blockComment[0], l.layout.blockComment[1]
}

// CommentStarts returns all that a comment can start with.
func (l *Language) CommentStarts() (out []string) {
	if y := l.layout; y != nil {
		for _, s := range []string{y.comment, y.blockComment[0]} {
			if s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// Level returns a level of indentation as most code in the language has it,
// for files that have none yet.
func (l *Language) Level() string {
	return cmp.Or(l.level, "  ")
}

// Quotes returns the quotes that text is put between.
func (l *Language) Quotes() string {
	y := l.layout
	if y == nil {
		return ""
	}
	if y.pairs != "" {
		return y.pairs
	}
	return y.quotes
}

// bracket is a place in a line where something is opened or closed.
type bracket struct {
	from, to int
	open     bool
}

func wordRune(c rune) bool {
	return c == '_' || c == '$' || c == '`' || unicode.IsLetter(c) || unicode.IsDigit(c)
}

// scan finds the brackets in a line, leaving out those in text and comments.
func (y *layout) scan(s string) []bracket {
	out, _ := y.read(s)
	return out
}

// onlyNames reports whether a word that opens something in SystemVerilog does not do so here, going
// by the word last, the character before it and what is after it: it can be the type of a port, or
// in a modport, or say which clocking block is the default or how a covergroup is sampled.
func onlyNames(w, last string, before rune, after string) bool {
	ends := ",)"
	switch w {
	case "class":
		return last == "interface" // which has opened it
	case "function":
		return last == "with" && unicode.IsSpace(before) // in Lua it can be a call of with
	case "interface":
		if last == "virtual" || strings.HasPrefix(after, ".") {
			return true
		}
	case "clocking":
		ends = ",);"
	default:
		return false
	}
	name := strings.TrimLeft(after, " \t")
	next := strings.TrimLeft(strings.TrimLeftFunc(name, wordRune), " \t")
	return next != "" && strings.IndexByte(ends, next[0]) >= 0
}

// commentAfter reports whether what starts a comment does so after a character, or 0 for none, where
// a command can start or not. In many languages a # within a word is no comment.
func (y *layout) commentAfter(before rune, command bool) bool {
	switch {
	case y.commandComment:
		return command && (before == 0 || before == ';' || unicode.IsSpace(before))
	case y.comment == "#":
		return before == 0 || unicode.IsSpace(before)
	}
	return true
}

// read also returns where a comment starts that goes on to the end of the line.
func (y *layout) read(s string) (out []bracket, end int) {
	blocked := false // by a word in unless
	last := ""       // the word before
	command := true  // whether a command can start here
	var before rune  // the character before, or 0
	for i := 0; i < len(s); {
		c, size := utf8.DecodeRuneInString(s[i:])
		rest := s[i:]
		switch {
		case y.comment != "" && strings.HasPrefix(rest, y.comment) && y.commentAfter(before, command):
			return out, i
		case y.blockComment[0] != "" && strings.HasPrefix(rest, y.blockComment[0]):
			end := strings.Index(rest, y.blockComment[1])
			if end < 0 {
				return out, i
			}
			size = end + len(y.blockComment[1])
		case strings.ContainsRune(y.quotes, c):
			for size < len(rest) && rune(rest[size]) != c {
				if rest[size] == '\\' && c != '`' {
					size++
				}
				size++
			}
			size = min(size+1, len(rest))
			command = false
		case c == '\\':
			_, n := utf8.DecodeRuneInString(rest[size:])
			size += n
		case wordRune(c):
			size = len(rest) - len(strings.TrimLeftFunc(rest, wordRune))
			w := rest[:size]
			if y.commands && !command {
				break
			}
			blocked = blocked || slices.Contains(y.unless, w)
			if y.keys && strings.HasPrefix(rest[size:], ":") {
				break
			}
			opens := slices.Contains(y.opens, w) && (!blocked || slices.Contains(y.always, w)) &&
				!onlyNames(w, last, before, rest[size:])
			closes := slices.Contains(y.closes, w)
			if closes {
				out = append(out, bracket{i, i + size, false})
			}
			if opens {
				out = append(out, bracket{i, i + size, true})
			}
			command = opens || closes || slices.Contains([]string{"if", "while", "until", "time"}, w)
			last = w
		default:
			if k := strings.IndexRune(y.brackets, c); k >= 0 {
				out = append(out, bracket{i, i + size, k%2 == 0})
			}
			if !unicode.IsSpace(c) {
				command = strings.ContainsRune(";&|({!", c)
			}
		}
		c, _ = utf8.DecodeLastRuneInString(s[:min(i+size, len(s))])
		before = c
		i += size
	}
	return out, len(s)
}

// split matches the brackets of a line with each other, and returns those
// that are left: first some that close, then some that open.
func split(all []bracket) (closing, opening []bracket) {
	for _, b := range all {
		switch {
		case b.open:
			opening = append(opening, b)
		case len(opening) > 0:
			opening = opening[:len(opening)-1]
		default:
			closing = append(closing, b)
		}
	}
	return closing, opening
}

// maxLines is how many lines are gone through for what a bracket closes.
const maxLines = 20000

func lineText(t text.Rope, line int) string { return t.Text(t.LineStart(line), t.LineEnd(line)) }

func space(s string) string { return s[:len(s)-len(strings.TrimLeft(s, " \t"))] }

// opener returns where the bracket is that the nth closing one, from 0, after
// the start of a line goes with.
func (y *layout) opener(t text.Rope, line, n int) (int, bracket, bool) {
	for i := line - 1; i >= 0 && i > line-maxLines; i-- {
		closing, opening := split(y.scan(lineText(t, i)))
		if n < len(opening) {
			return i, opening[len(opening)-1-n], true
		}
		n += len(closing) - len(opening)
	}
	return 0, bracket{}, false
}

// base returns the indentation of the statement that the start of a line is
// part of, and whether something in it is open, so that what comes next is
// inside it.
func (y *layout) base(t text.Rope, line int, s string) (ws string, open bool) {
	ws = space(s)
	for range maxLines {
		closing, opening := split(y.scan(s))
		open = open || len(opening) > 0
		if len(closing) == 0 {
			return ws, open
		}
		at, b, ok := y.opener(t, line, len(closing)-1)
		if !ok {
			return ws, open
		}
		line, s = at, lineText(t, at)[:b.from]
		ws = space(s)
	}
	return ws, open
}

// Indent returns the indentation of a new line after the part of a line that
// ends at an offset. level is that of one level.
func (l *Language) Indent(t text.Rope, at int, level string) string {
	line := t.Line(at)
	s := t.Text(t.LineStart(line), at)
	y := l.layout
	if y == nil || strings.TrimSpace(s) == "" {
		return space(s)
	}
	ws, open := y.base(t, line, s)
	_, end := y.read(s)
	body := strings.TrimSpace(s[:end])
	if y.colons {
		// What is in a list item lines up with its text.
		for strings.HasPrefix(body, "- ") {
			rest := strings.TrimLeft(body[1:], " ")
			if strings.Contains(rest, ": ") || strings.HasSuffix(rest, ":") {
				ws += strings.Repeat(" ", len(body)-len(rest))
			}
			body = rest
		}
		open = open || strings.HasSuffix(body, ":")
	}
	if y.cases && strings.HasSuffix(body, ":") && (strings.HasPrefix(body, "case ") || body == "default:") {
		open = true
	}
	if open {
		ws += level
	}
	return ws
}

// Closes returns the indentation that a line should have if all there is in
// the part of it that ends at an offset is something that closes what an
// earlier line opened. word says whether that can be a word, such as end.
func (l *Language) Closes(t text.Rope, at int, word bool) (string, bool) {
	line := t.Line(at)
	s := t.Text(t.LineStart(line), at)
	y := l.layout
	if y == nil {
		return "", false
	}
	body := strings.TrimSpace(s)
	if y.cases && strings.HasSuffix(body, ":") && (strings.HasPrefix(body, "case ") || body == "default:") {
		from, _, ok := y.opener(t, line, 0)
		if !ok {
			return "", false
		}
		return space(lineText(t, from)), true
	}
	found := y.scan(s)
	if len(found) == 0 || found[0].open || found[0].to-found[0].from != len(body) {
		return "", false
	}
	if c, _ := utf8.DecodeRuneInString(body); wordRune(c) != word {
		return "", false
	}
	from, b, ok := y.opener(t, line, 0)
	if !ok {
		return "", false
	}
	ws, _ := y.base(t, from, lineText(t, from)[:b.from])
	return ws, true
}

// StartsClosing reports whether a line starts with what closes an earlier one.
func (l *Language) StartsClosing(t text.Rope, line int) bool {
	y := l.layout
	if y == nil {
		return false
	}
	s := lineText(t, line)
	found := y.scan(s)
	return len(found) > 0 && !found[0].open && found[0].from == len(space(s))
}

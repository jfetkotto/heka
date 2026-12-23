// Package editorconfig reads .editorconfig files, in which a project says how its files are to
// be written, for all editors.
package editorconfig

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Name is what the files are called.
const Name = ".editorconfig"

const (
	maxFile    = 1 << 20 // bytes, as nobody writes more by hand
	maxPattern = 4096    // bytes, as other programs that read these files have it
	maxIndent  = 64      // columns
)

// Config is what applies to one file. What is not said is empty, 0 or nil.
type Config struct {
	Style     string // "tab" or "space"
	Size      int    // columns of a level, with spaces
	TabWidth  int
	MaxLine   int    // columns, or 0 if there is no limit
	Trim      *bool  // spaces at the ends of lines
	FinalLine *bool  // whether the last line has an ending
	EndOfLine string // "\n" or "\r\n"
	Charset   string // as it is called there
}

// For returns what the .editorconfig files say of a file, from its directory up to one that
// says it is the last. The error has all mistakes in them, and what makes sense still counts.
func For(path string) (Config, error) {
	var files []*file
	var bad []error
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		f, err := read(filepath.Join(dir, Name))
		bad = append(bad, err)
		if f != nil {
			f.dir = dir
			files = append(files, f)
			if f.root {
				break
			}
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	// What is nearer to the file, and further down, counts for more.
	said := map[string]property{}
	for _, f := range slices.Backward(files) {
		rel, err := filepath.Rel(f.dir, path)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		for _, s := range f.sections {
			if s.matches(rel) {
				for _, p := range s.properties {
					said[p.name] = p
				}
			}
		}
	}
	c, err := combine(said)
	return c, errors.Join(append(bad, err)...)
}

type file struct {
	dir      string
	root     bool
	sections []section
}

type section struct {
	pattern    *regexp.Regexp
	properties []property
}

type property struct {
	name, value string
	at          string // the file and line, for messages
}

// read returns nil if there is no such file.
func read(path string) (*file, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			return nil, nil
		}
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil // to read it could take for ever
	}
	r, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, maxFile))
	if err != nil {
		return nil, err
	}
	return parse(string(data), path)
}

func parse(s, path string) (*file, error) {
	f := &file{}
	var bad []error
	skip := false // in a section that makes no sense
	n := 0
	for line := range strings.Lines(strings.TrimPrefix(s, "\ufeff")) {
		n++
		at := fmt.Sprintf("%s:%d", path, n)
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if line[0] == '[' {
			end := strings.LastIndexByte(line, ']')
			if rest := strings.TrimSpace(line[end+1:]); end < 2 || rest != "" && rest[0] != '#' && rest[0] != ';' {
				bad, skip = append(bad, fmt.Errorf("%s: a section is a pattern in brackets, as in [*.c]", at)), true
				continue
			}
			if end-1 > maxPattern {
				bad, skip = append(bad, fmt.Errorf("%s: a pattern has no more than %d bytes", at, maxPattern)), true
				continue
			}
			p, err := compile(line[1:end])
			if skip = err != nil; skip {
				bad = append(bad, fmt.Errorf("%s: %w", at, err))
				continue
			}
			f.sections = append(f.sections, section{pattern: p})
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(name) == "" {
			bad = append(bad, fmt.Errorf("%s: this is neither [a pattern] nor name = value", at))
			continue
		}
		p := property{strings.ToLower(strings.TrimSpace(name)), strings.ToLower(uncommented(value)), at}
		switch i := len(f.sections) - 1; {
		case skip:
		case i >= 0:
			f.sections[i].properties = append(f.sections[i].properties, p)
		case p.name == "root":
			f.root = p.value == "true"
		}
	}
	return f, errors.Join(bad...)
}

// uncommented returns a value without a comment after it, which files from before that was
// dropped have. Nothing that is understood here has such a character.
func uncommented(value string) string {
	for i := 1; i < len(value); i++ {
		if (value[i] == '#' || value[i] == ';') && (value[i-1] == ' ' || value[i-1] == '\t') {
			value = value[:i]
			break
		}
	}
	return strings.TrimSpace(value)
}

// combine reads the properties that are known, and leaves out all others.
func combine(said map[string]property) (Config, error) {
	var c Config
	var bad []error
	get := func(name string) string {
		if v := said[name].value; v != "unset" {
			return v
		}
		return ""
	}
	wrong := func(name, want string) {
		p := said[name]
		bad = append(bad, fmt.Errorf("%s: %s is %s, not %q", p.at, name, want, p.value))
	}
	number := func(name string) int {
		v := get(name)
		if v == "" {
			return 0
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxIndent {
			wrong(name, fmt.Sprintf("a number from 1 to %d", maxIndent))
			return 0
		}
		return n
	}
	truth := func(name string) *bool {
		switch v := get(name); v {
		case "":
		case "true", "false":
			is := v == "true"
			return &is
		default:
			wrong(name, "true or false")
		}
		return nil
	}

	switch v := get("indent_style"); v {
	case "", "tab", "space":
		c.Style = v
	default:
		wrong("indent_style", "tab or space")
	}
	c.TabWidth = number("tab_width")
	if get("indent_size") == "tab" {
		c.Size = c.TabWidth
	} else {
		c.Size = number("indent_size")
	}
	if c.TabWidth == 0 {
		c.TabWidth = c.Size
	}
	if v := get("max_line_length"); v != "" && v != "off" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			wrong("max_line_length", "a number from 1, or off")
		} else {
			c.MaxLine = n
		}
	}
	c.Trim, c.FinalLine = truth("trim_trailing_whitespace"), truth("insert_final_newline")
	switch v := get("end_of_line"); v {
	case "":
	case "lf":
		c.EndOfLine = "\n"
	case "crlf":
		c.EndOfLine = "\r\n"
	default:
		wrong("end_of_line", "lf or crlf")
	}
	switch v := get("charset"); v {
	case "", "utf-8", "utf-8-bom", "utf-16le", "utf-16be", "latin1":
		c.Charset = v
	default:
		wrong("charset", "utf-8, utf-8-bom, utf-16le, utf-16be or latin1")
	}
	return c, errors.Join(bad...)
}

// pattern is what a section is for. Go has no way to compare numbers in a regex, so those are
// looked at afterwards.
func (s *section) matches(path string) bool { return s.pattern.MatchString(path) }

var numbers = regexp.MustCompile(`^\{([+-]?\d+)\.\.([+-]?\d+)\}`)

// compile reads a pattern: * is for any characters but /, ** for any at all, ? for one, [ab] and
// [!ab] for one of some or none of them, {a,b} for either and {1..9} for a number. Without a / it
// is for files in any directory, and else a path from where the .editorconfig is.
func compile(glob string) (*regexp.Regexp, error) {
	var out strings.Builder
	out.WriteString("^")
	if rest, ok := strings.CutPrefix(glob, "/"); ok {
		glob = rest
	} else if !strings.Contains(glob, "/") {
		out.WriteString("(?:.*/)?")
	}
	choices := choicesIn(glob)
	var closes []bool // for each { that is open, whether it is for a choice
	for i := 0; i < len(glob); i++ {
		rest := glob[i:]
		switch c := glob[i]; c {
		case '\\':
			if i++; i < len(glob) {
				i += literal(&out, glob[i:]) - 1
			} else {
				out.WriteString(`\\`)
			}
		case '*':
			switch {
			case strings.HasPrefix(rest, "**/") && (i == 0 || glob[i-1] == '/'):
				out.WriteString("(?:.*/)?") // which can be no directory at all
				i += 2
			case strings.HasPrefix(rest, "**"):
				out.WriteString(".*")
				i++
			default:
				out.WriteString("[^/]*")
			}
		case '?':
			out.WriteString("[^/]")
		case '[':
			end := strings.IndexByte(rest[1:], ']') + 1
			if end < 2 || strings.Contains(rest[:end], "/") {
				out.WriteString(`\[`)
				break
			}
			set, not := rest[1:end], ""
			if set[0] == '!' && len(set) > 1 {
				set, not = set[1:], "^/"
			}
			out.WriteString("[" + not + strings.NewReplacer(`\`, `\\`, "[", `\[`, "^", `\^`).Replace(set) + "]")
			i += end
		case '{':
			if m := numbers.FindStringSubmatch(rest); m != nil {
				a, err := strconv.Atoi(m[1])
				b, err2 := strconv.Atoi(m[2])
				if err != nil || err2 != nil {
					return nil, fmt.Errorf("the numbers in %s are too large", m[0])
				}
				out.WriteString(between(min(a, b), max(a, b)))
				i += len(m[0]) - 1
				break
			}
			choice, closed := choices[i]
			if !closed {
				out.WriteString(`\{`)
				break
			}
			closes = append(closes, choice)
			out.WriteString(map[bool]string{true: "(?:", false: `\{`}[choice])
		case '}':
			if len(closes) == 0 {
				out.WriteString(`\}`)
				break
			}
			out.WriteString(map[bool]string{true: ")", false: `\}`}[closes[len(closes)-1]])
			closes = closes[:len(closes)-1]
		case ',':
			if len(closes) > 0 && closes[len(closes)-1] {
				out.WriteString("|")
			} else {
				out.WriteString(",")
			}
		default:
			i += literal(&out, rest) - 1
		}
	}
	out.WriteString("$")
	re, err := regexp.Compile("(?s)" + out.String())
	if err != nil {
		return nil, fmt.Errorf("[%s] is no pattern", glob)
	}
	return re, nil
}

// between returns a regex for the numbers from a to b. To look at the number once all has
// matched is not enough: what else is in the pattern could have matched less or more of it.
func between(a, b int) string {
	var parts []string
	if a < 0 {
		parts = append(parts, "-0*(?:"+sizes(strings.TrimPrefix(strconv.Itoa(min(b, -1)), "-"), strings.TrimPrefix(strconv.Itoa(a), "-"))+")")
	}
	if a <= 0 && b >= 0 {
		parts = append(parts, "[+-]?0+")
	}
	if b > 0 {
		parts = append(parts, `\+?0*(?:`+sizes(strconv.Itoa(max(a, 1)), strconv.Itoa(b))+")")
	}
	return "(?:" + strings.Join(parts, "|") + ")"
}

// sizes does that for two numbers above 0 without a sign, for each number of digits by itself.
func sizes(a, b string) string {
	var parts []string
	for n := len(a); n <= len(b); n++ {
		from, to := "1"+strings.Repeat("0", n-1), strings.Repeat("9", n)
		if n == len(a) {
			from = a
		}
		if n == len(b) {
			to = b
		}
		parts = append(parts, digits(from, to))
	}
	return strings.Join(parts, "|")
}

// digits does that for two that have as many.
func digits(a, b string) string {
	if a == "" {
		return ""
	}
	n := len(a) - 1
	if a[0] == b[0] {
		return a[:1] + digits(a[1:], b[1:])
	}
	from, to := a[0], b[0]
	var parts []string
	if strings.Trim(a[1:], "0") != "" {
		parts = append(parts, a[:1]+digits(a[1:], strings.Repeat("9", n)))
		from++
	}
	if strings.Trim(b[1:], "9") != "" {
		parts = append(parts, b[:1]+digits(strings.Repeat("0", n), b[1:]))
		to--
	}
	if from <= to {
		parts = append(parts, fmt.Sprintf(`[%c-%c]\d{%d}`, from, to, n))
	}
	return "(?:" + strings.Join(parts, "|") + ")"
}

// literal writes the character that s starts with, and returns how many bytes it has.
func literal(out *strings.Builder, s string) int {
	_, n := utf8.DecodeRuneInString(s)
	s = s[:n]
	out.WriteString(regexp.QuoteMeta(s))
	return len(s)
}

// choicesIn finds the braces that are closed, by where they open, and whether they have a comma
// of their own, without which they stand for themselves. It looks at all of them at once: to
// look for the end of each by itself would take ever longer the more of them are open.
func choicesIn(glob string) map[int]bool {
	closed := map[int]bool{}
	type brace struct {
		at    int
		comma bool
	}
	var open []brace
	for i := 0; i < len(glob); i++ {
		switch n := len(open) - 1; {
		case glob[i] == '\\':
			i++
		case glob[i] == '{':
			open = append(open, brace{at: i})
		case n < 0:
		case glob[i] == ',':
			open[n].comma = true
		case glob[i] == '}':
			closed[open[n].at] = open[n].comma
			open = open[:n]
		}
	}
	return closed
}

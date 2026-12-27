package editor

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/worker"
)

// pathQuery is a path that is being typed in the text, or an environment variable
// in one.
type pathQuery struct {
	from int // where the name at the cursor starts in the line
	// dirs is what could be the directory before the name, as typed. The first one
	// that exists is meant.
	dirs []string
	open string // the $ or ${ of a variable, or ""
}

func (q *pathQuery) same(p *pathQuery) bool {
	return q != nil && p != nil && q.from == p.from && q.open == p.open && slices.Equal(q.dirs, p.dirs)
}

// pathList is what there is for a pathQuery.
type pathList struct {
	pathQuery
	items []*CompletionItem
}

// maxPath is how far back from the cursor a path can start, as a line can be very
// long.
const maxPath = 1000

var (
	// pathWord is what is before the cursor up to a space or something else that is
	// rarely in a path. Braces are only for variables.
	pathWord = regexp.MustCompile("(?:\\$\\{[A-Za-z_][A-Za-z0-9_]*\\}?|[^\\s\"'`()\\[\\]{}<>|;,&*])*$")
	// pathVariable is a variable at the end that could go on.
	pathVariable = regexp.MustCompile(`(?:^|[^\\$])(\$\{?)([A-Za-z_][A-Za-z0-9_]*)?$`)
	// pathFlag is an option that has its path right after it, as in -I/usr/include.
	pathFlag = regexp.MustCompile(`^-[A-Za-z]`)
)

// dollars are the languages where a $ outside of a string is most likely that of an
// environment variable. Elsewhere it is often a part of names, such as $display. A
// file called *.f is as often a list of files for a simulator as it is Fortran.
var dollars = []string{"", "bash", "fish", "fortran", "dockerfile"}

// quoteOpen returns where the string starts that the end of a line is in, after its
// quote, or -1.
func quoteOpen(line string) int {
	open, quote := -1, rune(0)
	last := ' '
	for i, c := range line {
		switch {
		case last == '\\':
			c = ' ' // so that the second of two does not count
		case quote != 0:
			if c == quote {
				open, quote = -1, 0
			}
		case c == '"' || c == '`' || c == '\'' && classify(last) != wordChar: // not don't or 4'h
			open, quote = i+utf8.RuneLen(c), c
		}
		last = c
	}
	return open
}

// pathBefore finds the path at the end of a line so far, or nil. What is not surely
// one counts only if it was asked for.
func pathBefore(line, lang string, asked bool) *pathQuery {
	quoted := quoteOpen(line)
	cut := max(len(line)-maxPath, 0)
	for cut < len(line) && !utf8.RuneStart(line[cut]) {
		cut++
	}
	word := cut + pathWord.FindStringIndex(line[cut:])[0]
	text := quoted >= 0 || slices.Contains(dollars, lang)

	if m := pathVariable.FindStringSubmatchIndex(line[word:]); m != nil {
		from := word + m[2]
		if !asked && (m[4] < 0 || !text && !strings.Contains(line[word:from], "/")) {
			return nil
		}
		return &pathQuery{from: from, open: line[from : word+m[3]]}
	}

	q := &pathQuery{from: strings.LastIndexByte(line, '/') + 1}
	var starts []int
	if quoted >= cut {
		starts = append(starts, quoted) // there can be spaces in it
	}
	starts = append(starts, word)
	if f := pathFlag.FindStringIndex(line[word:]); f != nil {
		starts = append(starts, word+f[1])
	}
	for i := word; i < len(line); i++ {
		switch line[i] {
		case '=', ':', '+', '@': // as in +incdir+$A/b and PATH=a:b
			starts = append(starts, i+1)
		case '$', '~':
			starts = append(starts, i)
		}
	}
	for _, at := range starts {
		if at >= q.from {
			continue
		}
		dir := line[at:q.from]
		if strings.Contains(dir, "//") || dir == "/" && !asked && quoted < 0 {
			continue // the start of a comment, an address, or the end of a tag
		}
		if !slices.Contains(q.dirs, dir) {
			q.dirs = append(q.dirs, dir)
		}
	}
	if len(q.dirs) > 0 {
		return q
	}
	if !asked || !text || strings.Contains(line[word:], "/") {
		return nil
	}
	// A name alone, in the directory that everything starts from.
	q.from, q.dirs = word, []string{""}
	if quoted >= cut {
		q.from = quoted
	}
	return q
}

// pathAtCursor finds the path before the main cursor, or nil.
func (e *Editor) pathAtCursor(asked bool) *pathQuery {
	if !e.options.Completion.Paths {
		return nil
	}
	t, at := e.view.doc.text, e.view.sel.Primary().Head
	return pathBefore(t.Text(t.LineStart(t.Line(at)), at), e.view.doc.Language(), asked)
}

type pathsFound struct {
	c    *Completion
	list *pathList
}

func (m pathsFound) apply(e *Editor) {
	if e.completion != m.c {
		return
	}
	m.c.answered()
	m.c.paths = m.list
	e.updateCompletion()
	e.nothingToComplete()
}

// askPaths looks for what a path can go on as. That can take a while on a disk
// that is elsewhere, so it is not done here and now.
func (e *Editor) askPaths(c *Completion, q *pathQuery) {
	// A path is most often meant from where the file is, or from where the editor,
	// and so a compiler, was started.
	var bases []string
	if c.doc.path != "" {
		bases = append(bases, filepath.Dir(c.doc.path))
	}
	if wd, err := os.Getwd(); err == nil && !slices.Contains(bases, wd) {
		bases = append(bases, wd)
	}
	c.paths = &pathList{pathQuery: *q}
	c.waiting++
	send := e.sender(c.ctx)
	worker.Go(func() { send(pathsFound{c, &pathList{*q, q.find(bases)}}) })
}

// find returns what there is for a path, from the directories given if it is not
// from the root.
func (q *pathQuery) find(bases []string) []*CompletionItem {
	var out []*CompletionItem
	add := func(text, kind, detail string) {
		out = append(out, &CompletionItem{
			Completion: lsp.Completion{Label: text, Text: text, Filter: text, Sort: text, Kind: kind, Detail: detail},
			path:       true, resolved: true,
		})
	}
	if q.open != "" {
		for _, v := range variables(q.open, "") {
			value := os.Getenv(strings.Trim(v, "${}/"))
			if !filepath.IsAbs(value) {
				value = "" // it can be a secret
			}
			add(v, "variable", value)
		}
		return out
	}
	for _, typed := range q.dirs {
		dir, err := expandPath(typed)
		if err != nil {
			continue
		}
		from := bases
		if filepath.IsAbs(dir) {
			from = []string{""}
		}
		seen, found := map[string]bool{}, false
		for _, base := range from {
			names, err := list(filepath.Join(base, dir))
			found = found || err == nil
			for _, name := range names {
				if seen[name] {
					continue
				}
				seen[name] = true
				if strings.HasSuffix(name, "/") {
					add(name, "folder", "")
				} else {
					add(name, "file", "")
				}
			}
		}
		if found {
			break
		}
	}
	return out
}

// pathItems returns the items that go with what is typed, if the cursor is still at
// the same path.
func (e *Editor) pathItems(c *Completion) (out []*CompletionItem) {
	if c.paths == nil || len(c.paths.items) == 0 || !c.paths.same(e.pathAtCursor(c.asked)) {
		return nil
	}
	t, at := c.doc.text, c.view.sel.Primary().Head
	from := t.LineStart(t.Line(at)) + c.paths.from
	typed := t.Text(from, at)
	to := at
	if c.paths.open == "${" && strings.HasPrefix(t.Text(at, t.LineEnd(t.Line(at))), "}") {
		to++ // the one that came with the {
	}
	for _, it := range c.paths.items {
		if c.paths.open == "" && strings.HasPrefix(it.Text, ".") && !strings.HasPrefix(typed, ".") {
			continue
		}
		rank, ok := completionRank(typed, it.Text)
		// A dot is for what is hidden, and not for all that has an extension.
		if !ok || rank > 2 || rank == 2 && strings.HasPrefix(typed, ".") || it.Text == typed {
			continue
		}
		it.from, it.to, it.rank = from, to, rank-10 // before all else
		out = append(out, it)
	}
	return out
}

// typedPath is called after a character has been typed. It reports whether that was
// a part of a path, for which there is nothing more to do.
func (e *Editor) typedPath(char string) bool {
	c := e.completion
	q := e.pathAtCursor(c != nil && c.asked)
	if q == nil {
		return false
	}
	at := e.view.sel.Primary().Head
	first, _ := utf8.DecodeRuneInString(char)
	word := e.options.Completion.Auto && (classify(first) == wordChar || unicode.IsDigit(first)) &&
		e.longEnough(at) && !e.view.doc.inComment(at)
	if c != nil && c.paths != nil && c.paths.same(q) {
		e.refreshCompletion()
		e.updateCompletion()
		if word && c.trigger != "" && len(c.items) == 0 {
			e.complete("", false) // it was no path, as in a/b of numbers
		}
		return true
	}
	if !e.options.Completion.Auto {
		return false
	}
	if word {
		char = "" // others can have something too
	}
	e.complete(char, false)
	return true
}

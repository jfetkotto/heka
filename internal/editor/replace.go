package editor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/picker"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

// replacing is what :replace found, for the user to look at before it is done.
type replacing struct {
	re     *regexp.Regexp
	with   template
	dir    string
	picker *Picker
	hits   []picker.Hit
	left   map[int]bool // the hits that are to stay as they are
	more   bool         // whether there are others that are not listed
}

// template is what to put in place of a match: texts and groups, one after another.
type template []templatePart

type templatePart struct {
	text  string
	group int // or -1 if it is the text
}

// parseTemplate reads what to put in place of a match. $1 and ${1} are what a group has, and
// ${name} that of one with a name. Any other $ is only that, as many languages have names
// with one. \n and \t are a new line and a tab, and \$ and \\ what follows the backslash.
func parseTemplate(s string, re *regexp.Regexp) (template, error) {
	var out template
	var sb strings.Builder
	group := func(n int) {
		if sb.Len() > 0 {
			out = append(out, templatePart{sb.String(), -1})
			sb.Reset()
		}
		out = append(out, templatePart{"", n})
	}
	for i := 0; i < len(s); i++ {
		switch rest := s[i+1:]; {
		case s[i] == '\\' && rest != "" && strings.IndexByte(`nt\$`, rest[0]) >= 0:
			sb.WriteString(map[byte]string{'n': "\n", 't': "\t", '\\': `\`, '$': "$"}[rest[0]])
			i++
		case s[i] == '$' && rest != "" && (rest[0] == '{' || rest[0] >= '0' && rest[0] <= '9'):
			name, size := "", 0
			if rest[0] == '{' {
				end := strings.IndexByte(rest, '}')
				if end < 0 {
					sb.WriteByte('$')
					continue
				}
				name, size = rest[1:end], end+1
			} else {
				for size < len(rest) && rest[size] >= '0' && rest[size] <= '9' {
					size++
				}
				name = rest[:size]
			}
			n, err := strconv.Atoi(name)
			if err != nil {
				if n = re.SubexpIndex(name); n < 0 {
					sb.WriteByte('$')
					continue
				}
			}
			if n > re.NumSubexp() || n < 0 {
				return nil, fmt.Errorf("there is no group %s in the pattern: \\$ is only a $", name)
			}
			group(n)
			i += size
		default:
			sb.WriteByte(s[i])
		}
	}
	if sb.Len() > 0 {
		out = append(out, templatePart{sb.String(), -1})
	}
	return out, nil
}

// changes returns what replaces the matches in a line, from its start.
func (r *replacing) changes(line string) (out []edit.Change) {
	for _, m := range r.re.FindAllStringSubmatchIndex(line, -1) {
		var sb strings.Builder
		for _, p := range r.with {
			if p.group < 0 {
				sb.WriteString(p.text)
			} else if a, b := m[2*p.group], m[2*p.group+1]; a >= 0 {
				sb.WriteString(line[a:b])
			}
		}
		if s := sb.String(); s != line[m[0]:m[1]] {
			out = append(out, edit.Change{From: m[0], To: m[1], Text: s})
		}
	}
	return out
}

// after returns a line as it will be.
func (r *replacing) after(line string) string {
	var sb strings.Builder
	at := 0
	for _, c := range r.changes(line) {
		sb.WriteString(line[at:c.From])
		sb.WriteString(c.Text)
		at = c.To
	}
	return sb.String() + line[at:]
}

// splitPattern splits what is typed after :replace at spaces. Unlike for a program a
// backslash stays, as it means something in a regex, but for one before a space or a quote.
func splitPattern(line string) (args []string, err error) {
	var sb strings.Builder
	in, quote := false, byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '\\' && i+1 < len(line) && quote != '\'':
			i++
			in = true
			if next := line[i]; next == quote || quote == 0 && strings.IndexByte(` '"`, next) >= 0 {
				sb.WriteByte(next)
			} else {
				sb.WriteByte('\\')
				sb.WriteByte(next)
			}
		case quote != 0 && c == quote:
			quote = 0
		case quote != 0:
			sb.WriteByte(c)
		case (c == '\'' || c == '"') && !in:
			in, quote = true, c
		case c == ' ' || c == '\t':
			if in {
				args = append(args, sb.String())
				sb.Reset()
			}
			in = false
		default:
			in = true
			sb.WriteByte(c)
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("there is no second %c", quote)
	}
	if in {
		args = append(args, sb.String())
	}
	return args, nil
}

// replaceTyped looks for a pattern in the project, and lists what would be replaced.
func (e *Editor) replaceTyped(line string, _ bool) error {
	args, err := splitPattern(line)
	switch {
	case err != nil:
		return err
	case len(args) == 0:
		e.promptTyped("replace ")
		return nil
	case len(args) == 1:
		return errors.New("replace it with what? Two quotes ('') are for nothing")
	case len(args) > 2:
		return errors.New("a pattern and what replaces it: put quotes around what has spaces in it")
	case args[0] == "":
		return errors.New("there is no pattern")
	}
	// Case matters, as FIFO would become what is to replace fifo.
	re, err := regexp.Compile(args[0])
	if err != nil {
		return errors.New(strings.TrimPrefix(err.Error(), "error parsing regexp: "))
	}
	with, err := parseTemplate(args[1], re)
	if err != nil {
		return err
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	dir := picker.Root(wd, e.options.ProjectMarkers)
	r := &replacing{re: re, with: with, dir: dir, left: map[int]bool{}}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Picker{Title: "Replace", Paths: false, loading: true, cancel: cancel, replacing: r, lasts: true}
	p.again = func() { e.fail(e.replaceTyped(line, false)) }
	r.picker = p
	p.mark = func(item int) string {
		if r.left[item] {
			return "[ ] "
		}
		return "[x] "
	}
	p.diff = r.diff
	width := e.tabWidths()
	p.tabs = func(item int) int {
		if item >= len(r.hits) {
			return tabWidth
		}
		return width(filepath.Join(dir, r.hits[item].Path))
	}
	p.at = func(item int) (*place, string) { return r.place(item), "" }
	p.accept = func(item int, as openAs) error {
		if as != openHere {
			return e.splitAnd(as, func() error { return e.goTo(r.place(item)) })
		}
		p.lasts = false // what is left is found anew
		return e.replaceAll(r)
	}
	e.openPicker(p)
	s := picker.Search{Dir: dir, Pattern: args[0], Instead: e.unwritten(dir), Exclude: e.options.Exclude, Links: e.options.FollowSymlinks}
	send, open := e.sender(ctx), map[string]bool{}
	for _, d := range e.docs {
		open[d.path] = true
	}
	worker.Go(func() {
		var hits []picker.Hit
		err := s.Run(ctx, func(h []picker.Hit) { hits = append(hits, h...) })
		slices.SortFunc(hits, picker.Hit.Compare)
		send(replaceFound{r, onceEach(dir, hits, open), err})
	})
	return nil
}

// onceEach leaves out the hits in files that are there by another name too, through a link.
// The name that one is open by stays, as only its hits are in the text that is not written.
func onceEach(dir string, hits []picker.Hit, open map[string]bool) []picker.Hit {
	names, by := map[string]string{}, map[string]string{}
	for _, h := range hits {
		if names[h.Path] != "" {
			continue
		}
		path := filepath.Join(dir, h.Path)
		real := path
		if to, err := filepath.EvalSymlinks(path); err == nil {
			real = to
		}
		names[h.Path] = real
		if by[real] == "" || open[path] {
			by[real] = h.Path
		}
	}
	return slices.DeleteFunc(hits, func(h picker.Hit) bool { return by[names[h.Path]] != h.Path })
}

type replaceFound struct {
	r    *replacing
	hits []picker.Hit
	err  error
}

func (f replaceFound) apply(e *Editor) {
	r, p := f.r, f.r.picker
	if e.picker != p {
		return
	}
	p.loading = false
	if f.err != nil {
		p.note, r.more = f.err.Error(), true
	}
	for _, h := range f.hits {
		if len(h.Raw) < picker.MaxText/2 && r.after(h.Raw) == h.Raw {
			continue // it is there already, or rg reads the pattern in another way
		}
		r.hits = append(r.hits, h)
		p.items = append(p.items, fmt.Sprintf("%s:%d  %s", h.Path, h.Line+1, h.Text))
	}
	if len(r.hits) == 0 && f.err == nil {
		e.closePicker()
		e.miss("there is nothing to replace")
		return
	}
	r.name()
	p.filter(false)
	e.settlePicker()
}

// name has the title say how much is to be done.
func (r *replacing) name() {
	files := map[string]bool{}
	for i, h := range r.hits {
		if !r.left[i] {
			files[h.Path] = true
		}
	}
	r.picker.Title = fmt.Sprintf("Replace in %d of %d lines, %s", len(r.hits)-len(r.left), len(r.hits), number(len(files), "file", "files"))
}

func (r *replacing) place(item int) *place {
	h := r.hits[item]
	return &place{path: filepath.Join(r.dir, h.Path), line: h.Line, col: h.Col, size: h.Size, text: picker.Start(h.Raw)}
}

// toggle leaves a hit out, or takes it in again.
func (r *replacing) toggle(item int, leave bool) {
	if leave {
		r.left[item] = true
	} else {
		delete(r.left, item)
	}
}

// replaceKey does what a key does in the list of :replace, if it is for that.
func (e *Editor) replaceKey(k term.KeyEvent) bool {
	p := e.picker
	r := p.replacing
	if r == nil || p.loading {
		return r != nil && k.String() == "ret" // or it would do only a part
	}
	switch k.String() {
	case "C-x":
		if item, ok := p.item(); ok {
			r.toggle(item, !r.left[item])
			p.chosen = min(p.chosen+1, len(p.matches)-1)
			p.follow()
		}
	case "A-x":
		leave := slices.ContainsFunc(p.matches, func(i int) bool { return !r.left[i] })
		for _, i := range p.matches {
			r.toggle(i, leave)
		}
	default:
		return false
	}
	r.name()
	return true
}

// diff returns what will change in the file of an item, from that on.
func (r *replacing) diff(item int) (out []DiffLine) {
	if item >= len(r.hits) {
		return nil
	}
	path, last := r.hits[item].Path, -1
	out = []DiffLine{{Kind: DiffNote, Text: path}}
	for i := item; i < len(r.hits) && r.hits[i].Path == path && len(out) < maxDiff; i++ {
		h := r.hits[i]
		if last >= 0 && h.Line > last+1 {
			out = append(out, DiffLine{Kind: DiffGap})
		}
		last = h.Line
		if r.left[i] {
			out = append(out, DiffLine{DiffSame, h.Line, h.Raw})
			continue
		}
		out = append(out, DiffLine{DiffRemoved, h.Line, h.Raw})
		for s := range strings.SplitSeq(r.after(h.Raw), "\n") {
			out = append(out, DiffLine{DiffAdded, h.Line, s})
		}
	}
	return out
}

// replaceAll makes the changes that were not left out. Files get opened for that and are not
// written, so that each can be looked at and undone.
func (e *Editor) replaceAll(r *replacing) error {
	done, files, stale := 0, 0, 0
	var first error
	opened := e.opened() // before there are as many as this opens
	for i := 0; i < len(r.hits); {
		path := r.hits[i].Path
		var hits []picker.Hit
		for ; i < len(r.hits) && r.hits[i].Path == path; i++ {
			if !r.left[i] {
				hits = append(hits, r.hits[i])
			}
		}
		if len(hits) == 0 {
			continue
		}
		n, skipped, err := e.replaceIn(r, opened(filepath.Join(r.dir, path)), hits)
		if err != nil && first == nil {
			first = fmt.Errorf("%s: %w", path, err)
		}
		stale += skipped
		if done += n; n > 0 {
			files++
		}
	}
	said := fmt.Sprintf("%s replaced in %s, which :wa writes", number(done, "match", "matches"), number(files, "file", "files"))
	if done == 0 {
		said = "nothing was replaced"
	}
	if r.more {
		said += "; not all of the project was listed"
	}
	if stale > 0 {
		said += fmt.Sprintf("; left out %s changed meanwhile", number(stale, "line", "lines"))
	}
	if first != nil {
		return fmt.Errorf("%s; %w", said, first)
	}
	if stale > 0 {
		return errors.New(said)
	}
	e.say("%s", said)
	return nil
}

func number(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, more)
}

// replaceIn makes the changes to a file, by the path that it is open by if it is. stale is how many
// lines are not as they were found.
func (e *Editor) replaceIn(r *replacing, path string, hits []picker.Hit) (done, stale int, err error) {
	d, _ := e.docOrPath(path)
	fresh := d == nil
	if fresh {
		if d, err = openDocument(path); err != nil {
			return 0, 0, err
		}
	}
	if d.hex != nil {
		return 0, 0, errInHex
	}
	var changes []edit.Change
	for _, h := range hits {
		if h.Line > lastLine(d.text) || lineText(d, h.Line) != picker.Start(h.Raw) {
			stale++
			continue
		}
		start := d.text.LineStart(h.Line)
		for _, c := range r.changes(strings.TrimSuffix(d.text.Text(start, d.text.LineEnd(h.Line)), "\r")) {
			changes = append(changes, edit.Change{From: start + c.From, To: start + c.To, Text: d.withEnds(c.Text)})
		}
	}
	if len(changes) == 0 {
		return 0, stale, nil
	}
	c, err := edit.NewChangeSet(d.text.Len(), changes...)
	if err != nil {
		return 0, stale, err
	}
	if fresh {
		e.openBehind(d, e.home)
	}
	if d.hex != nil { // it is not text after all
		return 0, stale, errInHex
	}
	e.changeWhole(d, c)
	return len(changes), stale, nil
}

// unwritten returns the texts of what is open below a directory and not written, by path.
func (e *Editor) unwritten(dir string) map[string]text.Rope {
	out := map[string]text.Rope{}
	for _, d := range e.docs {
		if rel, err := filepath.Rel(dir, d.path); d.path != "" && d.Modified() && err == nil && filepath.IsLocal(rel) {
			out[rel] = d.fileText()
		}
	}
	return out
}

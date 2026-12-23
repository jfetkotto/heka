package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
)

// gotoFile goes to what the text at the cursor leads to: what a server says, or
// else the file or web page that it names.
func (e *Editor) gotoFile() {
	d, v := e.view.doc, e.view
	s, err := e.serverFor("documentLink", "links")
	if err != nil {
		e.fail(e.openNamed())
		return
	}
	at, version := e.cursor(v), d.version
	params := map[string]any{"textDocument": map[string]any{"uri": d.uri}}
	e.request(s, "textDocument/documentLink", params, func(s *server, answer json.RawMessage) (func(*Editor), error) {
		links, err := lsp.ParseLinks(answer)
		if err != nil {
			return nil, err
		}
		return func(e *Editor) {
			if e.view != v || v.doc != d || d.version != version {
				e.fail(errMeanwhile)
				return
			}
			enc := s.client.Encoding()
			i := slices.IndexFunc(links, func(l lsp.Link) bool {
				return enc.Offset(d.text, l.Range.Start) <= at && at < enc.Offset(d.text, l.Range.End)
			})
			if i < 0 {
				e.fail(e.openNamed())
				return
			}
			l := links[i]
			if l.Target == "" && s.client.Resolves("documentLinkProvider") {
				answer, err := e.waitFor(s, "documentLink/resolve", l.Raw, saveLimit)
				if err == nil {
					l, err = lsp.ParseLink(answer)
				}
				if err == nil && (e.view != v || v.doc != d) {
					err = errMeanwhile
				}
				if err != nil {
					e.fail(err)
					return
				}
			}
			if l.Target == "" {
				e.fail(e.openNamed())
				return
			}
			e.fail(e.followLink(s, l.Target))
		}, nil
	})
}

// followLink goes to a URI.
func (e *Editor) followLink(s *server, uri string) error {
	path, isFile := lsp.Path(uri)
	if !isFile {
		return e.openPage(uri)
	}
	line, col := lsp.LinePlace(uri)
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		e.pickFile(path)
		return nil
	}
	if s.client == nil {
		return s.ended()
	}
	at := lsp.Position{Line: line, Character: col}
	return e.followPlace(s, e.finder(s).place(lsp.Location{Path: path, Range: lsp.Range{Start: at, End: at}}))
}

// openPage has the system open a web page.
func (e *Editor) openPage(address string) error {
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	// Whatever else could start any program there is.
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("heka does not open %s", address)
	}
	if err := e.openURL(address); err != nil {
		return fmt.Errorf("%s cannot be opened: %w", address, err)
	}
	e.say("opened %s", address)
	return nil
}

var (
	webPage = regexp.MustCompile("https?://[^\\s<>\"'`]+")
	// fileLine is what compilers put after the name of a file.
	fileLine = regexp.MustCompile(`^(.+?):(\d+)(?::(\d+))?:?$`)
)

// openNamed opens the file or web page whose name is at the cursor. What is selected
// is tried last, as going somewhere selects too, and that can be half of a name.
func (e *Editor) openNamed() error {
	d, r, at := e.view.doc, e.view.sel.Primary(), e.cursor(e.view)
	line := d.text.Line(at)
	// No more than is needed of a line that can be very long.
	from, to := max(d.text.LineStart(line), at-maxPath), min(d.text.LineEnd(line), at+maxPath)
	around, at := d.text.Text(from, to), min(at, to)-from
	for _, m := range webPage.FindAllStringIndex(around, -1) {
		if address := trimAddress(around[m[0]:m[1]]); m[0] <= at && at < m[0]+len(address) {
			return e.openPage(address)
		}
	}
	names := namesAt(around, at)
	if r.Len() <= maxPath {
		if name := strings.TrimSpace(d.text.Text(r.From(), r.To())); name != "" && !strings.Contains(name, "\n") {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return errors.New("there is no name of a file here")
	}
	for _, name := range names {
		if path, at, ok := e.findNamed(name); ok {
			if info, err := os.Stat(path); err == nil && info.IsDir() {
				e.pickFile(path)
				return nil
			}
			var err error
			e.jump(func() {
				if err = e.Open(path); err == nil && at.Line > 0 {
					t := e.view.doc.text
					start := t.LineStart(min(at.Line-1, lastLine(t)))
					off := start
					for off < t.LineEnd(t.Line(start)) && off-start < at.Character-1 {
						off = t.NextGrapheme(off) // compilers count bytes
					}
					e.setSelection(e.view, edit.Select(0, edit.Point(off)))
					e.align(e.view.height / 2)
				}
			})
			return err
		}
	}
	return fmt.Errorf("there is no file %s", names[0])
}

// trimAddress takes off what more likely ends the sentence that an address is in.
func trimAddress(s string) string {
	for {
		was := s
		s = strings.TrimRight(s, ".,;:!?*")
		for _, p := range []string{"()", "[]", "{}"} {
			if strings.HasSuffix(s, p[1:]) && strings.Count(s, p[1:]) > strings.Count(s, p[:1]) {
				s = s[:len(s)-1]
			}
		}
		if s == was {
			return s
		}
	}
}

// namesAt returns what can be the name of a file around a place in a line, the most
// likely first.
func namesAt(line string, at int) []string {
	var out []string
	add := func(s string) {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, quote := range []string{`"`, "'", "`"} {
		to := strings.Index(line[at:], quote)
		if to > 0 && strings.Count(line[:at], quote)%2 == 1 {
			add(line[strings.LastIndex(line[:at], quote)+1 : at+to]) // there can be spaces in it
		}
	}
	const ends = " \t\"'`()[]<>|;,&*"
	from, to := strings.LastIndexAny(line[:at], ends)+1, len(line)
	if n := strings.IndexAny(line[at:], ends); n >= 0 {
		to = at + n
	}
	if from >= to {
		return out
	}
	word := line[from:to]
	add(word)
	add(strings.TrimRight(word, ".:!?"))
	// As in +incdir+$A/b, PATH=a:b and -I/usr/include.
	const joins = "=:+@"
	first, last := from, to
	if n := strings.LastIndexAny(line[from:at], joins); n >= 0 {
		first = from + n + 1
	}
	if n := strings.IndexAny(line[at:to], joins); n >= 0 {
		last = at + n
	}
	add(line[first:to])
	add(line[first:last])
	if f := pathFlag.FindString(word); f != "" {
		add(word[len(f):])
	}
	return out
}

// findNamed finds a file from where the document is, or from where the editor was
// started. at is the line and column after its name, from 1, or 0.
func (e *Editor) findNamed(name string) (path string, at lsp.Position, ok bool) {
	var bases []string
	if p := e.view.doc.path; p != "" {
		bases = append(bases, filepath.Dir(p))
	}
	if wd, err := os.Getwd(); err == nil {
		bases = append(bases, wd)
	}
	try := func(name string) bool {
		expanded, err := expandPath(name)
		if err != nil || expanded == "" {
			return false
		}
		from := bases
		if filepath.IsAbs(expanded) {
			from = []string{""}
		}
		for _, base := range from {
			path = filepath.Join(base, expanded)
			if _, err := os.Stat(path); err == nil {
				return true
			}
		}
		return false
	}
	if try(name) {
		return path, at, true
	}
	if m := fileLine.FindStringSubmatch(name); m != nil && try(m[1]) {
		at.Line, _ = strconv.Atoi(m[2])
		at.Character, _ = strconv.Atoi(m[3])
		return path, at, true
	}
	return "", at, false
}

// hintsHere returns the inlay hints beside the word at the cursor, with all that
// the server has to say of them.
func (e *Editor) hintsHere() (out []lsp.InlayHint, s *server) {
	d, at := e.view.doc, e.cursor(e.view)
	from, to := at, d.text.NextGrapheme(at)
	if at < d.text.Len() && wordByte(d.text.Byte(at)) {
		for from > 0 && wordByte(d.text.Byte(from-1)) {
			from--
		}
		for to < d.text.Len() && wordByte(d.text.Byte(to)) {
			to++
		}
	}
	shown := d.InlayHints(from, to)
	for _, u := range slices.Clone(d.upkeep) {
		if u.kind != inlays || u.s.client == nil || s != nil && u.s != s {
			continue
		}
		for _, x := range shown {
			if !slices.ContainsFunc(u.hints, func(h InlayHint) bool { return string(h.raw) == string(x.raw) }) {
				continue
			}
			h, err := lsp.ParseInlayHint(x.raw)
			if err != nil {
				continue
			}
			if u.since.Empty() && u.s.client != nil && u.s.client.Resolves("inlayHintProvider") {
				// Without an answer there is still what it said before.
				if answer, err := e.waitFor(u.s, "inlayHint/resolve", h.Raw, saveLimit); err == nil {
					if more, err := lsp.ParseInlayHint(answer); err == nil {
						h = more
					}
				}
			}
			s = u.s
			out = append(out, h)
		}
	}
	return out, s
}

// hintBlocks returns what there is to say about hints, and all of those that are
// not shown in full.
func (e *Editor) hintBlocks() []block {
	var out []block
	hints, _ := e.hintsHere()
	for _, h := range hints {
		var about []block
		for _, said := range h.About {
			about = append(about, hoverBlocks(said)...)
		}
		if len(about) == 0 && text.Width(h.Label) <= e.options.InlayHints.Length {
			continue
		}
		if len(out) > 0 {
			out = append(out, block{rule: true})
		}
		out = append(append(out, block{spans: []HoverSpan{{h.Label, "ui.virtual.inlay-hint"}}}), about...)
	}
	return out
}

// gotoHint goes to what the inlay hints beside the cursor are about, such as where
// a type is defined.
func (e *Editor) gotoHint() {
	hints, s := e.hintsHere()
	if len(hints) == 0 {
		e.nothing("goto_hint", "inlay hints", "there is no inlay hint here")
		return
	}
	var locations []lsp.Location
	for _, h := range hints {
		locations = append(locations, h.Locations...)
	}
	if s.client == nil {
		e.fail(s.ended())
		return
	}
	e.choosePlace(s, e.finder(s).places(locations), "place that this hint leads to", "Hints")
}

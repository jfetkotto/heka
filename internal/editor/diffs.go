package editor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/disk"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/hexdump"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

// Diff is what is to be compared: two files, or the files of two versions.
type Diff struct {
	files    [2]string
	versions *git.Versions
	args     []string
	// Alone is set if there is nothing else to do than to look at it, so that to close it
	// is to leave.
	Alone bool
}

// FindDiff finds out what there is to compare. args are as for heka diff.
func FindDiff(ctx context.Context, dir string, args []string) (*Diff, error) {
	if len(args) == 2 && !slices.Contains(args, "--") {
		a, errA := os.Stat(args[0])
		b, errB := os.Stat(args[1])
		switch {
		case errA != nil || errB != nil:
		case a.IsDir() && b.IsDir():
			return nil, errors.New("heka compares files, and not directories")
		case os.SameFile(a, b):
			return nil, errors.New("both are the same file")
		case !a.IsDir() && !b.IsDir():
			return &Diff{files: [2]string(args), args: args}, nil
		}
	}
	v, err := git.Compare(ctx, dir, args)
	if err != nil {
		return nil, err
	}
	return &Diff{versions: v, args: args}, nil
}

// Empty reports whether there is nothing that differs.
func (d *Diff) Empty() bool { return d.versions != nil && len(d.versions.Files) == 0 }

// what returns what is compared, for a title.
func (d *Diff) what() string {
	if d.versions.To.Now() {
		return "now and " + d.versions.From.Name
	}
	return d.versions.From.Name + " and " + d.versions.To.Name
}

// ShowDiff shows two files or versions side by side. If there are several files to choose
// from, it lists them.
func (e *Editor) ShowDiff(d *Diff) error {
	switch {
	case d.versions == nil:
		return e.compareFiles(d)
	case d.Empty():
		e.miss("nothing differs between %s", d.what())
		return nil
	case len(d.versions.Files) == 1:
		return e.compareVersions(d, d.versions.Files[0])
	}
	e.diffed, d.Alone = d.args, false // one is closed to look at the next
	e.listDiff(d)
	return nil
}

// compareFiles shows two files side by side, both of which can be changed.
func (e *Editor) compareFiles(d *Diff) error {
	if c := e.view.compared; c != nil {
		e.endCompare(c)
	}
	var docs []*Document
	for _, path := range d.files {
		// git says /dev/null for a file that is not there, and a shell can give a pipe.
		if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			docs = append(docs, fixedFile(path, path, string(data)))
			continue
		}
		if err := e.Open(path); err != nil {
			return err
		}
		docs = append(docs, e.view.doc)
	}
	if err := e.compare(docs[0], docs[1]); err != nil {
		return err
	}
	e.view.compared.alone = d.Alone
	e.gotoFirst()
	e.settle()
	if len(e.view.compared.cols[0].hunks) == 0 {
		e.say("both have the same text")
		if e.view.doc.hex != nil {
			e.say("both have the same bytes")
		}
	} else {
		e.saySizes()
	}
	return nil
}

// compareVersions shows a file in two versions side by side. If one of them is now, it is
// the file itself, to be changed.
func (e *Editor) compareVersions(d *Diff, c git.Changed) error {
	v := d.versions
	path := v.Name(c)
	_, gone := os.Stat(path)
	if v.To.Now() && gone == nil {
		if err := e.Open(e.asOpened(path)); err != nil {
			return err
		}
		e.layout() // which ends what was compared before
	}
	m := toCompare{view: e.view, doc: e.view.doc, first: true, alone: d.Alone}
	messages := e.messages
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		from, to, err := v.Data(ctx, c)
		m.err = err
		m.was = fixedFile(versionTitle(c.Path, v.From, c.From.Mode != ""), c.Path, from)
		if !v.To.Now() || gone != nil {
			m.now = fixedFile(versionTitle(c.Path, v.To, c.To.Mode != ""), c.Path, to)
		} else {
			m.was.loose = v.Repo.Loose(ctx, c.Path)
		}
		messages <- m
	})
	return nil
}

// asOpened returns the path that a file is open by, which others can know by another one.
func (e *Editor) asOpened(path string) string { return e.opened()(path) }

// opened returns asOpened for many files, which looks at those that are open only once.
func (e *Editor) opened() func(path string) string {
	type file struct {
		path string
		info os.FileInfo
	}
	var open []file
	known := map[string]string{}
	for _, d := range e.docs {
		if d.path != "" {
			known[d.path] = d.path
			if info, err := os.Stat(d.path); err == nil {
				open = append(open, file{d.path, info})
			}
		}
	}
	return func(path string) string {
		if name, ok := known[path]; ok {
			return name
		}
		known[path] = path
		info, err := os.Stat(path)
		if err != nil {
			return path
		}
		for _, f := range open {
			// Two names that are no links have a file each, for all that anyone can tell, unless
			// it can have only one: then it is in another case, or é in another way.
			if os.SameFile(info, f.info) && (filepath.Base(f.path) == filepath.Base(path) || disk.LinkedTo(f.path) == disk.LinkedTo(path) || onlyName(info)) {
				known[path] = f.path
				break
			}
		}
		return known[path]
	}
}

// onlyName reports whether a file has just one name, with no hard links to it.
func onlyName(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink == 1
}

func versionTitle(path string, v git.Version, there bool) string {
	name := v.Name
	if v.Now() {
		name = "now"
	} else if strings.HasPrefix(v.ID, v.Name) {
		name = short(v.ID)
	}
	if !there {
		name += " (not there)"
	}
	return path + " @ " + name
}

// gotoFirst goes to the first difference in the main column.
func (e *Editor) gotoFirst() {
	v := e.view
	if hunks := v.compared.cols[0].hunks; len(hunks) > 0 {
		t := v.doc.text
		line := min(hunks[0].B, lastLine(t))
		at := t.LineStart(line)
		if v.doc.hex != nil {
			at = v.firstByte(line)
		}
		e.setSelection(v, edit.Select(0, edit.Point(at)))
		e.layout()
		e.align(v.height / 3)
	}
}

// diffRead is what a file in the list has that differs.
type diffRead struct {
	p     *Picker
	lines map[int][]DiffLine
	busy  *bool
	item  int
	found []DiffLine
}

func (m diffRead) apply(e *Editor) {
	m.lines[m.item], *m.busy = m.found, false
	if e.picker == m.p {
		e.settlePicker() // which asks for the one that is chosen by now
	}
}

// listDiff lists the files that differ between two versions.
func (e *Editor) listDiff(d *Diff) {
	v := d.versions
	ctx, cancel := context.WithCancel(context.Background())
	p := &Picker{Title: "Differences between " + d.what(), Paths: true, cancel: cancel}
	for _, c := range v.Files {
		p.items = append(p.items, c.Path)
		s := fmt.Sprintf("+%d -%d", c.Added, c.Removed)
		switch {
		case c.Added < 0:
			s = "not text"
		case c.From.Mode == "":
			s = "new  " + s
		case c.To.Mode == "":
			s = "deleted  " + s
		}
		p.details = append(p.details, s)
	}
	l := e.lastHexLayout(&Document{})
	lines := map[int][]DiffLine{}
	busy := false // with one, as going through a long list must not start git for each
	note := func(s string) []DiffLine { return []DiffLine{{Kind: DiffNote, Text: s}} }
	p.diff = func(item int) []DiffLine {
		if l, ok := lines[item]; ok {
			return l
		}
		return note("")
	}
	width := e.tabWidths()
	p.tabs = func(item int) int { return width(v.Name(v.Files[item])) }
	send := e.sender(ctx)
	p.wants = func(item int) {
		if _, ok := lines[item]; ok || busy {
			return
		}
		busy = true
		c := v.Files[item]
		worker.Go(func() {
			limited, cancel := context.WithTimeout(ctx, gitLimit)
			defer cancel()
			from, to, err := v.Data(limited, c)
			if limited.Err() != nil {
				err = errors.New("git takes too long")
			}
			loose := false
			if err == nil && v.To.Now() && c.To.Mode != "" {
				var data []byte
				data, err = os.ReadFile(v.Name(c))
				to, loose = string(data), v.Repo.Loose(limited, c.Path)
			}
			found := note(fmt.Sprint(err))
			if err == nil {
				found = diffOf(from, to, l, loose)
			}
			send(diffRead{p, lines, &busy, item, found})
		})
	}
	p.accept = func(item int, _ openAs) error { return e.compareVersions(d, v.Files[item]) }
	e.openPicker(p)
	p.filter(false)
	e.settlePicker()
}

// diffOf returns all that differs between two files, in hex if one of them is not text. With
// loose the second can have other line ends.
func diffOf(from, to string, l hexdump.Layout, loose bool) (out []DiffLine) {
	was, _ := charset.Decode(from)
	now, _ := charset.Decode(to)
	var a, b []string
	var hunks []diff.Hunk
	if notText(text.New(was)) || notText(text.New(now)) {
		if max(len(from), len(to)) > hexLimit {
			return []DiffLine{{Kind: DiffNote, Text: "It is not text, and too large to show in hex."}}
		}
		x, y := &hexView{layout: l}, &hexView{layout: l}
		x.setBase(text.New(l.Dump(0, []byte(from))), []byte(from))
		y.setBase(text.New(l.Dump(0, []byte(to))), []byte(to))
		a, b, hunks = diff.Lines(x.base.String()), diff.Lines(y.base.String()), rowHunks(x, y)
		for i, h := range hunks { // all that follows an added byte can differ
			hunks[i].AEnd, hunks[i].BEnd = min(h.AEnd, h.A+maxDiff), min(h.BEnd, h.B+maxDiff)
		}
	} else {
		if loose {
			now = withEndsOf(now, was)
		}
		a, b = diff.Lines(was), diff.Lines(now)
		hunks = diff.Hunks(a, b)
	}
	for i, h := range hunks {
		if i > 0 {
			out = append(out, DiffLine{Kind: DiffNote})
		}
		if out = append(out, hunkDiff(a, b, h)...); len(out) > maxDiff {
			break
		}
	}
	if len(out) == 0 {
		return []DiffLine{{Kind: DiffNote, Text: "The lines are the same, but not what else git keeps of it."}}
	}
	return out
}

// typedDiff compares what is typed after :diff, or lists what that had the last time.
func (e *Editor) typedDiff(line string) error {
	args, err := splitArgs(line)
	if err != nil {
		return err
	}
	for i, a := range args {
		if args[i], err = expandPath(a); err != nil {
			return err
		}
	}
	if len(args) == 0 {
		args = e.diffed // which is as it was expanded then
	}
	dir, messages, v := e.gitDir(), e.messages, e.view
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		d, err := FindDiff(ctx, dir, args)
		messages <- diffFound{v, d, err}
	})
	return nil
}

type diffFound struct {
	view *View
	d    *Diff
	err  error
}

func (m diffFound) apply(e *Editor) {
	switch {
	case m.err != nil:
		e.fail(m.err)
		return
	case e.view != m.view || e.mode == Insert || e.picker != nil || e.prompt != nil:
		return // the user has gone on
	}
	e.jump(func() { e.fail(e.ShowDiff(m.d)) })
	e.settle()
}

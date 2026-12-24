package picker

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"regexp/syntax"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

// Hit is a line that a search found.
type Hit struct {
	Path     string // from the directory that was searched
	Line     int    // counting from 0
	Text     string // of the line, without the space it starts with
	From, To int    // where the match is in Text
	// Raw is the start of the line as it is in the text of the file, also with bytes in it that are
	// none, and Col and Size where the match is in the line.
	Raw       string
	Col, Size int
}

// Compare puts hits in the order of their files and lines.
func (h Hit) Compare(o Hit) int {
	return cmp.Or(cmp.Compare(h.Path, o.Path), cmp.Compare(h.Line, o.Line))
}

// Search is what to look for.
type Search struct {
	Dir        string
	Pattern    string // a regex, which has to be valid
	IgnoreCase bool
	// Instead has text to search in place of what is in some files, by path:
	// those that were changed and not written.
	Instead map[string]text.Rope
	Exclude Exclude // of the project that Dir is the top of
	Links   bool    // whether to search what links lead to
	// Keep says which of the lines that the pattern finds count, or is nil if all do. Only
	// those are listed, and there is a limit only to how many of them. It gets one at a time.
	Keep func(Hit) bool
}

const (
	maxHits     = 10_000  // nobody goes through more
	MaxText     = 400     // bytes of a line that are kept
	maxSearched = 8 << 20 // the size of a file that is searched without rg
	maxArgs     = 100_000 // bytes of the paths that rg gets, as a system has a limit
	often       = 50 * time.Millisecond
)

var (
	errEnough  = fmt.Errorf("only the first %d lines are listed", maxHits)
	errLineEnd = errors.New("each line is searched by itself, and the pattern has the end of one in it")
)

// refused is what rg says about a pattern that it does not take.
type refused string

func (r refused) Error() string { return string(r) }

// Run searches the files that Files would list, and gives what it finds to
// found, some at a time and in no order. It uses rg if there is one, which is
// much faster.
func (s Search) Run(ctx context.Context, found func([]Hit)) error {
	re, forRg, err := s.regex()
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	c := &collector{found: found, keep: s.Keep, stop: stop, last: time.Now()}
	if rg, err := exec.LookPath("rg"); err == nil {
		err = s.ripgrep(ctx, rg, forRg, re, c)
		if !errors.As(err, new(refused)) || c.n > 0 {
			return c.end(err)
		}
	}
	return c.end(s.search(ctx, re, c))
}

// regex returns the pattern, and also as rg has to get it, which has a dialect of its own: a
// brace is not a character there, && in a class is what two have in common, and what a letter is
// goes by Unicode. How Go writes a pattern that it has read means the same in both, but for \b,
// and for the start and the end of the text: to Go that is a line, and to rg the file.
func (s Search) regex() (re *regexp.Regexp, forRg string, err error) {
	pattern := s.Pattern
	if s.IgnoreCase {
		pattern = "(?i)" + pattern
	}
	if re, err = regexp.Compile(pattern); err != nil {
		return nil, "", err
	}
	tree, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil, "", err
	}
	if err := byLine(tree); err != nil {
		return nil, "", err
	}
	return re, asciiWords.Replace(tree.String()), nil
}

// asciiWords says to rg what \b is to Go. The first two are for a backslash before a b.
var asciiWords = strings.NewReplacer(`\\`, `\\`, `\b`, `(?-u:\b)`, `\B`, `(?-u:\B)`)

// byLine makes the start and the end of the text in a pattern those of a line.
func byLine(re *syntax.Regexp) error {
	switch re.Op {
	case syntax.OpBeginText:
		re.Op = syntax.OpBeginLine
	case syntax.OpEndText:
		re.Op = syntax.OpEndLine
	case syntax.OpLiteral:
		if slices.Contains(re.Rune, '\n') {
			return errLineEnd
		}
	}
	for _, sub := range re.Sub {
		if err := byLine(sub); err != nil {
			return err
		}
	}
	return nil
}

// collector gathers hits from several goroutines, to pass them on in batches.
type collector struct {
	sync.Mutex
	found func([]Hit)
	keep  func(Hit) bool
	stop  func()
	batch []Hit
	n     int
	last  time.Time
}

func (c *collector) add(hits ...Hit) {
	c.Lock()
	defer c.Unlock()
	if c.keep != nil {
		hits = slices.DeleteFunc(hits, func(h Hit) bool { return !c.keep(h) })
	}
	if over := c.n + len(hits) - maxHits; over > 0 {
		hits = hits[:max(len(hits)-over, 0)]
		defer c.stop()
	}
	c.n += len(hits)
	c.batch = append(c.batch, hits...)
	if len(c.batch) > 0 && time.Since(c.last) > often {
		c.found(c.batch)
		c.batch, c.last = nil, time.Now()
	}
}

func (c *collector) end(err error) error {
	c.Lock()
	defer c.Unlock()
	if len(c.batch) > 0 {
		c.found(c.batch)
	}
	if c.n >= maxHits {
		return errEnough
	}
	return err
}

// ripgrep has rg search the project, and at the same time each directory that a link in it leads
// to. rg could follow them by itself, but would go by what is ignored where the link is, and not
// where the files are, and also follow one to all of the disk.
//
// rg has rules of its own for what to look at. What it passes by, though git lists it, it gets by
// name afterwards: files that are ignored and tracked all the same, hidden ones in the repositories
// of a project that is in none itself, and those that links lead to. It would take about three
// times as long to give it all files so.
func (s Search) ripgrep(ctx context.Context, rg, pattern string, re *regexp.Regexp, c *collector) error {
	all := jobs{turns: make(chan struct{}, maxRepositories)}
	args := []string{"--color=never", "--no-heading", "--with-filename", "--line-number", "--case-sensitive", "--regexp=" + pattern}
	if !strings.Contains(s.Pattern, `\r`) && !strings.Contains(s.Pattern, "\r") {
		args = append(args, "--crlf") // so that $ is at the end of such a line too
	}
	search := func(at linked, files []string) {
		all.start(func() error {
			excluded, lines := s.Exclude.matcher(""), decoder{dir: s.Dir}
			return s.runRipgrep(ctx, rg, at, args, files, func(r *bufio.Reader) error {
				path, err := r.ReadString(0) // by itself, as there can be a line end in it
				if err != nil {
					return err
				}
				line, err := readLine(r)
				if err != nil {
					return err
				}
				number, text, ok := strings.Cut(line, ":")
				n, err := strconv.Atoi(number)
				if !ok || err != nil {
					return nil
				}
				path = filepath.Join(at.path, afterNotes(strings.TrimSuffix(path, "\x00")))
				if _, changed := s.Instead[path]; !changed && !excluded(path, false) {
					c.add(hit(re, path, n-1, lines.decode(path, n-1, text)))
				}
				return nil
			})
		})
	}
	top := linked{real: s.Dir}
	places := []linked{top}
	search(top, nil)

	open := s.open()
	rest := map[string]bool{} // what is listed, and then what is left of it
	found := func(files []string) {
		for _, f := range files {
			rest[f] = true
			open.look(f)
		}
	}
	l := lister{exclude: s.Exclude, onlyGit: true}
	var listed error
	if s.Links {
		listed = l.follow(ctx, s.Dir, "", found, func(at linked) {
			places = append(places, at)
			search(at, nil)
		})
	} else {
		_ = l.files(ctx, s.Dir, "", found) // without it there is still what rg looks at
	}
	var others []string // what rg looks at, but is not listed
	if len(rest)+len(open) > 0 {
		var mu sync.Mutex
		for _, at := range places {
			all.start(func() error {
				return s.runRipgrep(ctx, rg, at, []string{"--files"}, nil, func(r *bufio.Reader) error {
					path, err := r.ReadString(0)
					if err != nil {
						return err
					}
					path = filepath.Join(at.path, strings.TrimSuffix(path, "\x00"))
					mu.Lock()
					defer mu.Unlock()
					open.look(path)
					if rest[path] {
						delete(rest, path)
					} else {
						others = append(others, path)
					}
					return nil
				})
			})
		}
	}
	if err := all.wait(); err != nil {
		return err
	}

	s.searchOpen(re, c, open)
	files := s.passedBy(rest, others)
	for size, from, i := 0, 0, 0; i < len(files); i++ {
		if size += len(files[i]) + 1; size > maxArgs || i == len(files)-1 {
			search(top, files[from:i+1])
			size, from = 0, i+1
		}
	}
	return cmp.Or(all.wait(), listed)
}

// runRipgrep runs rg in the project, or in a directory that a link in it leads to, on some files or
// else on all that it looks at there. read is called for what it says until that is an error.
func (s Search) runRipgrep(ctx context.Context, rg string, at linked, args, files []string, read func(*bufio.Reader) error) error {
	args = append([]string{"--no-config", "--no-messages", "--null"}, args...)
	if len(files) == 0 {
		// Without a path it could wait for something on its input.
		files = []string{"./"}
		// What .ignore has is for rg only, and Files knows nothing of it.
		args = append(args, "--no-ignore-dot")
		if _, ok := repository(at.real); ok {
			// There git knows which hidden files matter.
			args = append(args, "--hidden", "--glob=!.git")
		}
		if at.path == "" { // elsewhere paths from the top mean nothing
			args = append(args, s.Exclude.ripgrep()...)
		}
	}
	cmd := exec.CommandContext(ctx, rg, slices.Concat(args, []string{"--"}, files)...)
	cmd.Dir = at.real
	var complaint bytes.Buffer
	cmd.Stderr = &complaint
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	for r := bufio.NewReaderSize(out, 64<<10); err == nil; {
		err = read(r)
	}
	err = cmd.Wait()
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil {
		if exit.ExitCode() == 1 {
			return nil // it found nothing
		}
		// Files that cannot be read are not worth a word, with what there is
		// in others. --no-messages leaves only what is wrong with the regex.
		first, _, _ := strings.Cut(strings.TrimSpace(complaint.String()), "\n")
		if first == "" {
			return nil
		}
		return refused(first)
	}
	return err
}

// passedBy returns those of the files that rg has not looked at which it is to be given. For others
// it is known that it has looked at them. One of them can be the same file by another name, as git
// can have readme for README, and has its own way to say é on macOS.
func (s Search) passedBy(rest map[string]bool, others []string) []string {
	type id struct{ dev, ino uint64 }
	ids := func(paths []string) []id {
		look := os.Lstat
		if s.Links {
			look = os.Stat
		}
		out := make([]id, len(paths))
		inParts(len(paths), func(from, to int) {
			for i := from; i < to; i++ {
				if info, err := look(filepath.Join(s.Dir, paths[i])); err == nil && info.Mode().IsRegular() {
					if st, ok := info.Sys().(*syscall.Stat_t); ok {
						out[i] = id{uint64(st.Dev), st.Ino}
					}
				}
			}
		})
		return out
	}
	var files []string
	for _, f := range slices.Sorted(maps.Keys(rest)) {
		if _, changed := s.Instead[f]; !changed {
			files = append(files, f)
		}
	}
	seen := map[id]bool{{}: true} // which is for what is no file, or not there
	is := ids(files)
	if slices.ContainsFunc(is, func(x id) bool { return x != id{} }) {
		for _, x := range ids(others) {
			seen[x] = true
		}
	}
	var out []string
	for i, f := range files {
		if !seen[is[i]] {
			out = append(out, f)
		}
	}
	return out
}

// jobs does things at the same time, as many as there are turns.
type jobs struct {
	turns chan struct{}
	wg    sync.WaitGroup
	mu    sync.Mutex
	err   error // the first
}

func (j *jobs) start(f func() error) {
	j.wg.Go(func() {
		defer worker.Catch()
		j.turns <- struct{}{}
		defer func() { <-j.turns }()
		if err := f(); err != nil {
			j.mu.Lock()
			defer j.mu.Unlock()
			j.err = cmp.Or(j.err, err)
		}
	})
}

// wait returns once all is done that was started.
func (j *jobs) wait() error {
	j.wg.Wait()
	return j.err
}

// openFiles says for each file that is open with changes whether the files that are searched have
// it among them. Letters count as small ones, as a disk can take README for readme.
type openFiles map[string]bool

func (s Search) open() openFiles {
	o := openFiles{}
	for path := range s.Instead {
		o[strings.ToLower(path)] = false
	}
	return o
}

func (o openFiles) look(path string) {
	if len(o) == 0 {
		return
	}
	if _, ok := o[strings.ToLower(path)]; ok {
		o[strings.ToLower(path)] = true
	}
}

// searchOpen searches the texts of the files that are open with changes. One that is there and not
// among the files that are searched, such as one that git ignores, is not searched for being open.
func (s Search) searchOpen(re *regexp.Regexp, c *collector, open openFiles) {
	out := s.Exclude.matcher("")
	for path, t := range s.Instead {
		if !open[strings.ToLower(path)] {
			if _, err := os.Lstat(filepath.Join(s.Dir, path)); err == nil {
				continue
			}
		}
		if !out(path, false) {
			c.add(searchText(re, path, t.String(), s.most())...)
		}
	}
}

// note is the end of a line in which rg says that a binary file has more in it. There is no NUL after
// the path in such a line, so that it seems to be a part of the next path.
var note = regexp.MustCompile(`\(found "[^"\n]*" byte around offset [0-9]+\)\r?\n`)

func afterNotes(path string) string {
	if all := note.FindAllStringIndex(path, -1); all != nil {
		return path[all[len(all)-1][1]:]
	}
	return path
}

// readLine reads a line, of which it drops what is beyond the buffer: some
// files have everything on one.
func readLine(r *bufio.Reader) (string, error) {
	part, err := r.ReadSlice('\n')
	line := string(part)
	for errors.Is(err, bufio.ErrBufferFull) {
		_, err = r.ReadSlice('\n')
	}
	if errors.Is(err, io.EOF) && line != "" {
		err = nil
	}
	return strings.TrimRight(line, "\r\n"), err
}

// decoder turns the lines that rg gives, which are as they are in the files, into those of the text
// that heka has for a file. A line does not always say what it is in, and all of a file does.
type decoder struct {
	dir     string
	path    string // the last one with a line that is not UTF-8
	oneByte bool   // whether each character is a byte in that
}

func (d *decoder) decode(path string, n int, line string) string {
	if n == 0 {
		line = strings.TrimPrefix(line, "\ufeff")
	}
	if utf8.ValidString(line) {
		return line
	}
	if d.path != path {
		d.path, d.oneByte = path, oneByte(filepath.Join(d.dir, path))
	}
	if d.oneByte {
		line, _ = charset.Decode(line)
	}
	return line
}

// oneByte reports whether a file is in an encoding with a byte for each character. If it is too large
// to look at, its lines have to do.
func oneByte(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxSearched {
		return true
	}
	data, err := os.ReadFile(path)
	_, in := charset.Decode(string(data))
	return err != nil || in == charset.Windows1252
}

// Start returns as much of a line as tells it from others, for what was found to be compared with
// what is there later. It is text whatever there is in the line, and what is left of a line ending
// does not count.
func Start(line string) string { return strings.TrimRight(onlyText(cut(line)), "\r") }

// cut returns no more of a line than is kept, and no part of a character.
func cut(line string) string {
	if len(line) <= MaxText {
		return line
	}
	n := MaxText
	for n > MaxText-utf8.UTFMax && !utf8.RuneStart(line[n]) {
		n--
	}
	return line[:n]
}

// onlyText returns a string with U+FFFD for each byte in it that is no text.
func onlyText(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	return string([]rune(s))
}

// hit returns a line as a hit, cut down to what can be shown of it.
func hit(re *regexp.Regexp, path string, n int, line string) Hit {
	shown := onlyText(line)
	h := Hit{Path: path, Line: n, Text: strings.TrimLeft(shown, " \t"), Raw: cut(line)}
	if m := re.FindStringIndex(line); m != nil {
		h.Col, h.Size = m[0], m[1]-m[0]
		space := len(shown) - len(h.Text)
		h.From = max(len(onlyText(line[:m[0]]))-space, 0)
		h.To = max(len(onlyText(line[:m[1]]))-space, 0)
	}
	h.Text = cut(h.Text)
	h.From, h.To = min(h.From, len(h.Text)), min(h.To, len(h.Text))
	h.Text = strings.ReplaceAll(h.Text, "\t", " ")
	return h
}

// most returns how many lines to find in one file at most.
func (s Search) most() int {
	if s.Keep != nil {
		return math.MaxInt // those that count can come after any number of others
	}
	return maxHits + 1
}

func searchText(re *regexp.Regexp, path, text string, most int) []Hit {
	var out []Hit
	for n := 0; text != ""; n++ {
		line, rest, _ := strings.Cut(text, "\n")
		line = strings.TrimSuffix(line, "\r")
		if re.MatchString(line) {
			if out = append(out, hit(re, path, n, line)); len(out) >= most {
				break
			}
		}
		text = rest
	}
	return out
}

// search does what rg does, for when there is none.
func (s Search) search(ctx context.Context, re *regexp.Regexp, c *collector) error {
	paths := make(chan string)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			defer worker.Catch()
			for path := range paths {
				full := filepath.Join(s.Dir, path)
				look := os.Lstat
				if s.Links {
					look = os.Stat
				}
				info, err := look(full)
				if err != nil || !info.Mode().IsRegular() || info.Size() > maxSearched {
					continue
				}
				data, err := os.ReadFile(full)
				text, _ := charset.Decode(string(data))
				if err != nil || strings.IndexByte(text[:min(len(text), 8000)], 0) >= 0 {
					continue
				}
				c.add(searchText(re, path, text, s.most())...)
			}
		})
	}
	open := s.open()
	err := Files(ctx, s.Dir, s.Exclude, "", s.Links, func(files []string) {
		for _, path := range files {
			open.look(path)
			if _, changed := s.Instead[path]; changed {
				continue
			}
			select {
			case paths <- path:
			case <-ctx.Done():
				return
			}
		}
	})
	close(paths)
	wg.Wait()
	s.searchOpen(re, c, open)
	return err
}

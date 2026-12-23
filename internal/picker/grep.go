package picker

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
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
	"time"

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
	// Raw is the start of the line as it is, and Col and Size where the match is in the line.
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
	out := s.Exclude.matcher("")
	for path, t := range s.Instead {
		if !out(path, false) {
			c.add(searchText(re, path, t.String(), s.most())...)
		}
	}
	if rg, err := exec.LookPath("rg"); err == nil {
		before := c.n
		if s.Links {
			err = s.ripgrepLinks(ctx, rg, forRg, re, c)
		} else {
			err = s.ripgrep(ctx, rg, forRg, re, c, []linked{{real: s.Dir}})
		}
		if !errors.As(err, new(refused)) || c.n > before {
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

// ripgrepLinks has rg search the project, and at the same time each file and directory that
// a link in it leads to. rg could follow them by itself, but would go by what is ignored
// where the link is, and not where the files are, and also follow one to all of the disk.
// Files share a process, as there can be thousands of links to them.
func (s Search) ripgrepLinks(ctx context.Context, rg, pattern string, re *regexp.Regexp, c *collector) error {
	var (
		wg    sync.WaitGroup
		once  sync.Mutex
		first error
	)
	fail := func(err error) {
		once.Lock()
		defer once.Unlock()
		if first == nil {
			first = err
		}
	}
	places := make(chan []linked, maxRepositories)
	for range maxRepositories {
		wg.Go(func() {
			defer worker.Catch()
			for l := range places {
				if err := s.ripgrep(ctx, rg, pattern, re, c, l); err != nil {
					fail(err)
				}
			}
		})
	}
	places <- []linked{{real: s.Dir}}
	search := func(l []linked) {
		select {
		case places <- l:
		case <-ctx.Done():
		}
	}
	var files []linked
	size := 0
	err := follow(ctx, s.Dir, s.Exclude, "", func([]string) {}, func(l linked) {
		if l.isDir {
			search([]linked{l})
			return
		}
		if size += len(l.real); size > maxArgs {
			search(files)
			files, size = nil, len(l.real)
		}
		files = append(files, l)
	})
	if len(files) > 0 {
		search(files)
	}
	close(places)
	wg.Wait()
	if first == nil {
		first = err
	}
	return first
}

// ripgrep has rg search the project, or what a link in it leads to: a directory, or some files.
// pattern is re in the dialect of rg.
func (s Search) ripgrep(ctx context.Context, rg, pattern string, re *regexp.Regexp, c *collector, places []linked) error {
	at := places[0]
	dir, what := at.real, []string{"./"}
	var links map[string][]string // to each file
	if at.path != "" && !at.isDir {
		dir, what, links = s.Dir, nil, map[string][]string{}
		for _, l := range places {
			if links[l.real] == nil {
				what = append(what, l.real)
			}
			links[l.real] = append(links[l.real], l.path)
		}
	}
	args := []string{"--no-config", "--no-messages", "--color=never", "--no-heading", "--with-filename", "--line-number", "--null", "--case-sensitive"}
	if !strings.Contains(s.Pattern, `\r`) && !strings.Contains(s.Pattern, "\r") {
		args = append(args, "--crlf") // so that $ is at the end of such a line too
	}
	if _, ok := repository(dir); ok {
		// There git knows which hidden files matter.
		args = append(args, "--hidden", "--glob=!.git")
	}
	if at.path == "" { // elsewhere paths from the top mean nothing
		args = append(args, s.Exclude.ripgrep()...)
	}
	args = append(args, "--regexp="+pattern, "--")
	// Without a path it could wait for something on its input.
	cmd := exec.CommandContext(ctx, rg, append(args, what...)...)
	cmd.Dir = dir
	var complaint bytes.Buffer
	cmd.Stderr = &complaint
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	r, excluded := bufio.NewReaderSize(out, 64<<10), s.Exclude.matcher("")
	for {
		line, err := readLine(r)
		if err != nil {
			break
		}
		path, rest, ok := strings.Cut(line, "\x00")
		number, text, ok2 := strings.Cut(rest, ":")
		n, err := strconv.Atoi(number)
		if !ok || !ok2 || err != nil {
			continue // it says something about a binary file
		}
		paths := links[path]
		if links == nil {
			paths = []string{filepath.Join(at.path, path)}
		}
		for _, path := range paths {
			if _, changed := s.Instead[path]; !changed && !excluded(path, false) {
				c.add(hit(re, path, n-1, text))
			}
		}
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

// hit returns a line as a hit, cut down to what can be shown of it.
func hit(re *regexp.Regexp, path string, n int, line string) Hit {
	line, _ = charset.Decode(line) // rg has it as it is in the file
	line = strings.ToValidUTF8(line, "\ufffd")
	h := Hit{Path: path, Line: n, Text: strings.TrimLeft(line, " \t")}
	h.Raw = strings.ToValidUTF8(line[:min(len(line), MaxText)], "")
	if m := re.FindStringIndex(line); m != nil {
		h.Col, h.Size = m[0], m[1]-m[0]
		cut := len(line) - len(h.Text)
		h.From, h.To = max(m[0]-cut, 0), max(m[1]-cut, 0)
	}
	if len(h.Text) > MaxText {
		h.Text = strings.ToValidUTF8(h.Text[:MaxText], "")
		h.From, h.To = min(h.From, len(h.Text)), min(h.To, len(h.Text))
	}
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
	err := Files(ctx, s.Dir, s.Exclude, "", s.Links, func(files []string) {
		for _, path := range files {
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
	return err
}

package git

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Blame is which commit a line comes from, and what that did to the file.
type Blame struct {
	ID      string // empty if the line is in no commit yet
	Author  string
	When    time.Time
	Message string
	// Line is where it was in the file as of that commit, from 0.
	Line int
	// Text is the file as of that commit, and Was as of the one before.
	Text, Was string
	// Before is that commit, and BeforePath what the file was called in it. Both are
	// empty if the file begins here.
	Before, BeforePath string
}

// BlameText finds out about a line, counted from 0, of a text that the file has now.
func (r *Repo) BlameText(ctx context.Context, path string, line int, text string) (*Blame, error) {
	if err := r.filtered(ctx, path); err != nil {
		return nil, err // every line would be taken for new
	}
	data, err := encodingOf(filepath.Join(r.Root, filepath.FromSlash(path))).Encode(text)
	if err != nil {
		data = text // only the lines with those characters are taken for new then
	}
	b, err := r.blame(ctx, line, data, "--contents", "-", "--", path)
	if b != nil && b.ID == "" {
		b.Text = text
	}
	return b, err
}

// BlameCommit finds out about a line of the file as of a commit.
func (r *Repo) BlameCommit(ctx context.Context, commit, path string, line int) (*Blame, error) {
	return r.blame(ctx, line, "", commit, "--", path)
}

var errBlame = errors.New("git blame says something unexpected")

func (r *Repo) blame(ctx context.Context, line int, in string, args ...string) (*Blame, error) {
	lines := fmt.Sprintf("%d,%d", line+1, line+1)
	out, err := run(ctx, r.Root, in, append([]string{"blame", "--porcelain", "--no-textconv", "-L", lines}, args...)...)
	if err != nil {
		return nil, err
	}
	first, rest, _ := strings.Cut(out, "\n")
	p := strings.Fields(first) // the commit, and the line in it and now
	if len(p) < 3 {
		return nil, errBlame
	}
	b, path := &Blame{ID: p[0]}, ""
	n, err := strconv.Atoi(p[1])
	if err != nil {
		return nil, errBlame
	}
	b.Line = n - 1
	for l := range strings.Lines(rest) {
		if strings.HasPrefix(l, "\t") {
			break // the line itself
		}
		key, value, _ := strings.Cut(strings.TrimSuffix(l, "\n"), " ")
		switch key {
		case "author":
			b.Author = value
		case "author-time":
			sec, _ := strconv.ParseInt(value, 10, 64)
			b.When = time.Unix(sec, 0)
		case "previous":
			b.Before, b.BeforePath, _ = strings.Cut(value, " ")
			b.BeforePath = unquoted(b.BeforePath)
		case "filename":
			path = unquoted(value)
		}
	}
	if b.Before != "" {
		if b.Was, err = r.text(ctx, b.BeforePath, b.Before+":"+b.BeforePath); err != nil {
			return nil, err
		}
	}
	if strings.Trim(b.ID, "0") == "" {
		b.ID, b.Text = "", in
		return b, nil
	}
	if b.Text, err = r.text(ctx, path, b.ID+":"+path); err != nil {
		return nil, err
	}
	message, err := run(ctx, r.Root, "", "show", "-s", "--no-show-signature", "--format=%B", b.ID)
	b.Message = strings.TrimSpace(message)
	return b, err
}

// unquoted returns a path that git has in quotes if there is something special in it.
func unquoted(s string) string {
	if strings.HasPrefix(s, `"`) {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
	}
	return s
}

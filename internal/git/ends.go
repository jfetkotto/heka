package git

import (
	"context"
	"strings"
)

// lineEnds is what git says of the line ends of a file: those that the index has, those on disk,
// and what its attributes make of them.
type lineEnds struct{ index, disk, attr string }

// lineEndsOf reads what ls-files --eol says, which is i/crlf w/crlf attr/text=auto, with spaces
// after each.
func lineEndsOf(s string) (e lineEnds) {
	e.index, s, _ = strings.Cut(strings.TrimPrefix(s, "i/"), " ")
	e.disk, s, _ = strings.Cut(strings.TrimPrefix(strings.TrimLeft(s, " "), "w/"), " ")
	e.attr = strings.TrimPrefix(strings.TrimSpace(s), "attr/")
	return e
}

// hasCRLF reports whether the index has line ends of CR LF.
func (e lineEnds) hasCRLF() bool { return e.index == "crlf" || e.index == "mixed" }

// guessed reports whether git has to find out by itself whether the file is text. It then leaves
// the line ends as they are if the index has CR LF.
func (e lineEnds) guessed() bool { return e.attr == "" || strings.HasPrefix(e.attr, "text=auto") }

// Loose reports whether it is no change to git if a file has other line ends on disk than in the
// index, as git add would write the same ones.
func (r *Repo) Loose(ctx context.Context, path string) bool {
	f := &File{Repo: r, Path: path}
	return f.readIndex(ctx) == nil && f.loose(ctx)
}

func (f *File) loose(ctx context.Context) bool {
	switch e := f.ends; {
	case !f.Index.Exists() || e.index == "-text" || e.hasCRLF() || e.attr == "-text":
		return false
	case !e.guessed():
		return true
	case e.disk == "-text":
		return false
	case e.attr != "":
		return true
	}
	out, err := run(ctx, f.Repo.Root, "", "config", "core.autocrlf")
	if err != nil {
		return false // it is not set
	}
	switch strings.ToLower(strings.TrimSpace(out)) {
	case "false", "no", "off", "0":
		return false
	}
	return true
}

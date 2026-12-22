package state

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Session is what was open in a project, and how it was shown.
type Session struct {
	Name string `json:",omitempty"` // or "" for what was open last
	// Root is the top of the project, and Dir where heka was started in it.
	Root, Dir string
	Time      time.Time
	Files     []Spot // in their order
	// Layout is how the screen was divided, or nil if none of the files were in view. Focus
	// is which of the views in it had the keys.
	Layout *Split `json:",omitempty"`
	Focus  int

	// Here is set if it is of the project that was asked about, and Before if it is not the
	// last one without a name but that before it.
	Here, Before bool `json:"-"`
}

// Spot is a place in a file.
type Spot struct {
	Path         string // absolute
	Line, Column int    // from 0, Column in bytes
	Top          int    // the first line in sight
	// Hex is set if the lines are those of the bytes shown in hex.
	Hex bool `json:",omitempty"`
	// Text is what is on the line, as it is for a Mark.
	Text string `json:",omitempty"`
}

// Split is a part of the screen: either a view of a file, or several parts beside or below
// one another.
type Split struct {
	View   *Spot    `json:",omitempty"`
	Beside bool     `json:",omitempty"`
	Parts  []*Split `json:",omitempty"`
}

// Views returns the places in it, from the top left.
func (s *Split) Views() []*Spot {
	if s == nil {
		return nil
	}
	if s.View != nil {
		return []*Spot{s.View}
	}
	var out []*Spot
	for _, p := range s.Parts {
		out = append(out, p.Views()...)
	}
	return out
}

// SessionWords are what a command can have in place of a name.
var SessionWords = []string{"add", "list", "rm"}

var sessionName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,99}$`)

// CheckSessionName returns an error for what cannot be the name of a session.
func CheckSessionName(name string) error {
	switch {
	case slices.Contains(SessionWords, name):
		return errors.New(name + " cannot be the name of a session, as there is a command called that")
	case !sessionName.MatchString(name):
		return errors.New("the name of a session has only letters, digits, -, _ and . in it, and begins with a letter or digit")
	}
	return nil
}

const (
	projectsDir   = "projects" // sessions has those that are running
	namedDir      = "named"
	beforeSession = ".before"
)

func (s *Store) sessionFile(x *Session) string {
	dir := filepath.Join(s.dir, projectsDir)
	switch {
	case x.Name != "":
		return filepath.Join(dir, namedDir, x.Name)
	case x.Before:
		return filepath.Join(dir, key(x.Root)+beforeSession)
	}
	return filepath.Join(dir, key(x.Root))
}

// SaveSession keeps a session in place of any other of that name, or without one of that
// project. With aside set the one that it replaces is kept as the one before. x must not be
// changed afterwards.
func (s *Store) SaveSession(x *Session, aside bool) {
	s.jobs <- func() {
		path := s.sessionFile(x)
		if aside && x.Name == "" {
			if err := os.Rename(path, path+beforeSession); err != nil && !errors.Is(err, fs.ErrNotExist) {
				s.fail(err)
				return // rather than lose it
			}
		}
		data, err := json.MarshalIndent(x, "", "\t")
		if err == nil {
			err = replaceFile(path, append(data, '\n'), false)
		}
		if err != nil {
			s.fail(err)
		}
	}
}

// RemoveSession forgets a session.
func (s *Store) RemoveSession(x *Session) {
	s.jobs <- func() {
		if err := os.Remove(s.sessionFile(x)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			s.fail(err)
		}
	}
}

// Sessions returns those with a name, and those without one of a project. The ones of that
// project come first, and else the latest does.
func (s *Store) Sessions(root string) []*Session {
	var out []*Session
	ch := make(chan struct{})
	s.jobs <- func() {
		defer close(ch)
		here := key(root)
		for _, before := range []bool{false, true} {
			if x := readSession(s.sessionFile(&Session{Root: root, Before: before})); x != nil && x.Name == "" {
				x.Here, x.Before = true, before
				out = append(out, x)
			}
		}
		dir := filepath.Join(s.dir, projectsDir, namedDir)
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			if x := readSession(filepath.Join(dir, e.Name())); x != nil && x.Name == e.Name() {
				x.Here = key(x.Root) == here
				out = append(out, x)
			}
		}
	}
	<-ch
	rank := func(x *Session) int {
		switch {
		case !x.Here:
			return 3
		case x.Before:
			return 2
		case x.Name == "":
			return 1
		}
		return 0
	}
	slices.SortStableFunc(out, func(a, b *Session) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), b.Time.Compare(a.Time))
	})
	return out
}

// readSession returns nil for one that is not there or makes no sense.
func readSession(path string) *Session {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	x := new(Session)
	if err := json.Unmarshal(data, x); err != nil || x.Root == "" || len(x.Files) == 0 {
		return nil
	}
	return x
}

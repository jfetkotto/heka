package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

// Mark is a place in a file that was given a name.
type Mark struct {
	Name         string
	Path         string // absolute
	Line, Column int    // from 0, Column in bytes
	// Text is what is on the line, to find it again if the file has changed,
	// or "" if that is not to be kept.
	Text string `json:",omitempty"`
	// Set is when it was set. It tells the mark from another of the same name
	// that was set since, perhaps in another session.
	Set time.Time
}

// Marks returns the marks that are kept.
func (s *Store) Marks() []Mark {
	var out []Mark
	ch := make(chan struct{})
	s.jobs <- func() {
		defer close(ch)
		out, _ = s.readMarks() // without them there is still an editor
	}
	<-ch
	return out
}

// SetMark keeps a mark, in place of any other of that name.
func (s *Store) SetMark(m Mark) {
	s.changeMarks(func(marks []Mark) []Mark {
		marks = slices.DeleteFunc(marks, func(o Mark) bool { return o.Name == m.Name })
		return append(marks, m)
	})
}

// MoveMark keeps where a mark is now, if it is still the one of its name.
func (s *Store) MoveMark(m Mark) {
	s.changeMarks(func(marks []Mark) []Mark {
		for i, o := range marks {
			if o.Name == m.Name && o.Set.Equal(m.Set) {
				marks[i] = m
			}
		}
		return marks
	})
}

// RemoveMark removes a mark, if it is still the one of its name.
func (s *Store) RemoveMark(m Mark) {
	s.changeMarks(func(marks []Mark) []Mark {
		return slices.DeleteFunc(marks, func(o Mark) bool { return o.Name == m.Name && o.Set.Equal(m.Set) })
	})
}

func (s *Store) marksFile() string { return filepath.Join(s.dir, "marks.json") }

func (s *Store) readMarks() ([]Mark, error) {
	data, err := os.ReadFile(s.marksFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil // there is nothing in it to mend
	}
	var marks []Mark
	err = json.Unmarshal(data, &marks)
	return marks, err
}

// changeMarks reads the marks, changes them and writes them back. Other
// sessions do the same, so each change is made to what is there at the time,
// and no two at once.
func (s *Store) changeMarks(f func([]Mark) []Mark) {
	s.jobs <- func() {
		err := func() error {
			if err := os.MkdirAll(s.dir, 0o700); err != nil {
				return err
			}
			lock, err := os.OpenFile(filepath.Join(s.dir, "marks.lock"), os.O_CREATE|os.O_RDWR, 0o600)
			if err != nil {
				return err
			}
			defer lock.Close()
			_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) // not all file systems can
			marks, err := s.readMarks()
			if err != nil {
				return err // rather than replace what could be mended
			}
			data, err := json.MarshalIndent(f(marks), "", "\t")
			if err != nil {
				return err
			}
			return replaceFile(s.marksFile(), append(data, '\n'), true)
		}()
		if err != nil {
			s.fail(err)
		}
	}
}

package editor

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"sync"
	"time"

	"github.com/jfetkotto/heka/internal/worker"
)

const (
	// fileWatch is how often to look whether something else has changed an open file. To
	// be told by the system would be sooner, but it does not know what other machines do
	// to a network drive.
	fileWatch = time.Second
	// fileRest is how long a file has to stay as it is before it is read, as not every
	// program writes one at once.
	fileRest = 100 * time.Millisecond
)

// fileWatcher looks for changes that something else makes to the open files.
type fileWatcher struct {
	mu    sync.Mutex
	files map[*Document]watchedFile
	// told has what was said of each file already, for it not to be said again.
	told map[*Document]watchedFile
	wake chan struct{}
}

type watchedFile struct {
	path string
	disk diskState // as the editor knows it
}

// keepFiles has the open files watched, as they are known now.
func (e *Editor) keepFiles() {
	w := e.fileWatcher
	if w == nil {
		if !e.options.AutoReload {
			return
		}
		w = &fileWatcher{told: map[*Document]watchedFile{}, wake: make(chan struct{}, 1)}
		e.fileWatcher = w
		worker.Go(func() { w.run(e.messages) })
	}
	files := map[*Document]watchedFile{}
	if e.options.AutoReload {
		for _, d := range e.docs {
			if d.path != "" && d.commit == nil {
				files[d] = watchedFile{d.path, d.disk}
			}
		}
	}
	w.mu.Lock()
	w.files = files
	w.mu.Unlock()
}

// ask has it look at once.
func (w *fileWatcher) ask() {
	select {
	case w.wake <- struct{}{}:
	default: // it is awake already
	}
}

// forget has it tell of a file again, as nothing was done about it yet.
func (w *fileWatcher) forget(d *Document) {
	w.mu.Lock()
	delete(w.told, d)
	w.mu.Unlock()
}

func (w *fileWatcher) run(messages chan<- Message) {
	look := time.NewTicker(fileWatch)
	for {
		select {
		case <-look.C:
		case <-w.wake:
		}
		if m := w.look(); len(m) > 0 {
			messages <- m
		}
	}
}

// look returns the files that are not as the editor knows them.
func (w *fileWatcher) look() (out filesChanged) {
	w.mu.Lock()
	files := maps.Clone(w.files)
	maps.DeleteFunc(w.told, func(d *Document, _ watchedFile) bool { _, open := files[d]; return !open })
	told := maps.Clone(w.told)
	w.mu.Unlock()

	changed := map[*Document]diskState{}
	for d, f := range files {
		now, err := diskNow(f.path)
		if err != nil {
			continue // it cannot be looked at now, which is no news of what is in it
		}
		if now == f.disk {
			if _, ok := told[d]; ok {
				w.forget(d) // it is back
			}
			continue
		}
		if was, ok := told[d]; !ok || was.path != f.path || was.disk != now {
			changed[d] = now
		}
	}
	if len(changed) == 0 {
		return nil
	}
	time.Sleep(fileRest)
	for d, state := range changed {
		f := files[d]
		if now, err := diskNow(f.path); err != nil || now != state {
			continue // it is still being written, and the next look finds it
		}
		c := fileChanged{doc: d, was: f}
		if state.exists {
			fresh, err := openDocument(f.path)
			if err != nil || fresh.disk != state {
				continue
			}
			c.fresh = fresh
		}
		w.mu.Lock()
		w.told[d] = watchedFile{f.path, state}
		w.mu.Unlock()
		out = append(out, c)
	}
	return out
}

// diskNow returns what a file is like now, which can be that there is none.
func diskNow(path string) (diskState, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return diskState{}, nil
	}
	if err != nil {
		return diskState{}, err
	}
	return stateOf(info), nil
}

// fileChanged is a file that something else has changed.
type fileChanged struct {
	doc   *Document
	was   watchedFile // the path can change without the file changing
	fresh *Document   // or nil if it is gone
}

type filesChanged []fileChanged

// sameBytes prevents a reload from marking an edit saved merely because
// differently encoded files display the same characters.
func (d *Document) sameBytes(fresh *Document) bool {
	if h := d.hex; h != nil {
		if !h.since.Empty() {
			return false // the dump still has edits that are absent from h.data
		}
		data, err := fresh.encoding.Encode(fresh.text.String())
		return err == nil && data == string(h.data)
	}
	if d.encoding.Same(fresh.encoding) {
		return d.text.String() == fresh.text.String()
	}
	want, err := d.encoding.Encode(d.text.String())
	if err != nil {
		return false
	}
	got, err := fresh.encoding.Encode(fresh.text.String())
	return err == nil && want == got
}

func (m filesChanged) apply(e *Editor) {
	var read, kept, gone []string
	for _, c := range m {
		d := c.doc
		f, open := e.fileWatcher.files[d]
		switch {
		case !open || !e.options.AutoReload || f != c.was || c.was.path != d.path || c.was.disk != d.disk:
			e.fileWatcher.forget(d) // it was written, read or closed meanwhile
		case c.fresh == nil:
			gone = append(gone, d.Name()) // the text stays, to be written again
			e.staleFile(d.path)
		case d.diskSum == c.fresh.diskSum && d.disk.exists:
			d.disk = c.fresh.disk // only its time is another
		case d.sameBytes(c.fresh):
			e.fail(e.replaceText(d, c.fresh)) // only what is known of the file is another
		case d.Modified():
			kept = append(kept, d.Name())
		case e.mode == Insert && d == e.view.doc:
			e.fileWatcher.forget(d) // the text is not to move under what is being typed
		default:
			e.fail(e.replaceText(d, c.fresh))
			d.git.stale = true
			read = append(read, d.Name())
			e.staleFile(d.path)
		}
	}
	if len(read) > 0 {
		e.settle()
	}
	switch {
	case len(kept) > 0:
		e.fail(fmt.Errorf("%s changed on disk, and here too: :reload! takes what is there, :w! writes what is here", someFiles(kept)))
	case len(gone) > 0:
		e.fail(fmt.Errorf("%s deleted on disk: :w writes it again", someFiles(gone)))
	case len(read) > 0:
		e.say("%s changed on disk, and read again", someFiles(read))
	}
}

func someFiles(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return fmt.Sprintf("%d files", len(names))
}

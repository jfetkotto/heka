// Package editor is the editor without its screen: the documents, what is
// selected in them, and what each key does.
//
// One goroutine owns an Editor and everything in it.
package editor

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/hexdump"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/picker"
	"github.com/jfetkotto/heka/internal/snippet"
	"github.com/jfetkotto/heka/internal/state"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

// Mode is what keys do at the moment.
type Mode int

const (
	Normal Mode = iota
	Select      // as Normal, but motions extend the selection
	Insert
)

func (m Mode) String() string { return [...]string{"NORMAL", "SELECT", "INSERT"}[m] }

// Clipboard is the system's clipboard.
type Clipboard interface {
	Copy(text string) error
	Paste() (string, error)
	// Waits reports whether the two can take long, and so are for another goroutine.
	Waits() bool
}

// Editor is the whole state of the editor.
type Editor struct {
	matched  matched
	docs     []*Document
	view     *View // the one that keys go to
	splits   *split
	side     *View      // the explorer at the left of them all, or nil
	views    []*View    // the explorer, and all that are in splits
	from     *View      // that had the keys before a panel got them
	quick    *quicklist // or nil
	explorer *explorer  // or nil, also kept while it is hidden
	w, h     int        // the space there is for them and the tabs
	last     *Document  // the one shown before this one
	seen     int        // counts up whenever another one is shown

	mode    Mode
	keymap  map[Mode]*keyNode
	node    *keyNode // where the keys so far have led, or nil
	pending []term.Key
	count   int             // typed before a command, or 0
	onChar  func(char rune) // takes the next character typed, if set
	char    string          // all of that one: a flag is several runes, and é can be two

	typedWord bool // the last key put a character of a word in

	dragging bool // the mouse button is down, on text

	registers registers
	findLast  func(*Editor) // repeats the last f, t, F or T
	repeats   repeats
	prompt    *Prompt
	picker    *Picker
	// configMistakes are those in .editorconfig files that have been told.
	configMistakes map[string]bool
	mistake        string // those to show now, or ""
	// lastPicker is the one closed last of those to come back to, or nil.
	lastPicker *Picker
	marks      map[rune]*place
	labels     []Label             // shown while onChar waits for what they say
	charHints  []Hint              // what onChar can be given, if that is worth saying
	start      *startMenu          // or nil
	going      bool                // through the jumps, which is not one itself
	histories  map[string][]string // what was entered in prompts, by label

	status    string
	statusErr bool
	missed    bool // whether it says that something is not there

	store    *state.Store // nil keeps nothing
	session  keptSession
	lastDir  string // that was the working directory before this one, or ""
	options  Options
	storeBad bool // whether it was said that keeping state fails

	servers      servers
	asking       asking
	questions    []userQuestion     // that servers have, for when nothing else is being done
	openURL      func(string) error // replaced in tests
	uses         uses
	linked       linked
	edits        int         // counts them, to see when there are none for a while
	hover        *Hover      // or nil
	completion   *Completion // or nil
	typeFormat   typeFormat
	notFormatted error // why the last file that was written is not
	// saving is set while a command writes files, and has how long each server was waited for
	// that did not answer.
	saving      map[*server]time.Duration
	signature   signature
	fill        *fill  // the snippet being filled in, or nil
	home        string // the project that a file is opened from, or ""
	messages    chan Message
	gitWatcher  *gitWatcher  // or nil
	fileWatcher *fileWatcher // or nil
	committing  int          // how many commits git is still making, as each repository can have one
	// refused has the commits that git did not make and whose message is still to be opened,
	// by the root of the repository.
	refused     map[string]*refusal
	inputs      int // counts the keys and the like, to know whether the user has gone on
	terminalRun *TerminalRun
	shellRun    *shellRun              // whose output is waited for, or nil
	noMerges    bool                   // whether histories leave out merges that change nothing themselves
	gitRuns     []*gitRun              // the first is what git is busy with
	toSolve     *Document              // what git waits for, or nil
	diffed      []string               // what :diff listed last, to list it again
	branches    map[string]git.Summary // of repositories, by their root
	blamed      *blaming               // or nil
	toTerminal  bool                   // whether a command for the terminal is being prepared
	deleting    int                    // how many times something is being deleted on a worker
	gitGiven    int                    // how many things gitDo was given that are not done
	gitLast     chan struct{}          // closed when git has done what it was last given, or nil

	now     func() time.Time
	quit    bool
	suspend bool
}

// Options are the settings.
type Options struct {
	// RestorePosition opens a file where the cursor last was in it.
	RestorePosition bool
	// PersistentUndo keeps the history of a file for the next time.
	PersistentUndo bool
	// ContinueComments starts a line after a comment with its sign.
	ContinueComments bool
	// TextWidth is how wide text is made, or 0 for 80 columns.
	TextWidth int
	// AutoPairs types brackets and quotes in twos.
	AutoPairs bool
	// TrimWhitespace removes spaces that nobody sees when a file is written.
	TrimWhitespace bool
	// SoftWrap has lines that are too long go on in the next row.
	SoftWrap bool
	// ScrollOff is what is kept in sight around the cursor, or nil for five lines.
	ScrollOff *ScrollOff
	// NoNumbers leaves out the line numbers, but not the room for signs.
	NoNumbers bool
	// ToggleWords are lists of words that take the place of each other.
	ToggleWords [][]string
	// TodoWords say in a comment that something is left to do.
	TodoWords TodoWords
	// EditorConfig has the .editorconfig files of a project count.
	EditorConfig bool
	// AutoReload reads files again that something else has changed, unless there are
	// changes to them that are not written.
	AutoReload bool
	// KeyHints shows what can follow the keys typed so far of a command.
	KeyHints bool
	// SemanticHighlighting has colours from what language servers know of names.
	SemanticHighlighting bool
	InlayHints           InlayOptions
	// SearchHighlights marks all matches of a search.
	SearchHighlights bool
	// SymbolHighlights shows where else the name at the cursor is used, and
	// ColourPreviews what a colour in the text looks like.
	SymbolHighlights, ColourPreviews bool
	// LinkedEditing changes what is linked to a name along with it, such as the
	// other tag of an element.
	LinkedEditing bool
	// ProjectMarkers are the files or directories that the top of a project has, those
	// that count for more first.
	ProjectMarkers []string
	// Exclude is what is left out when files are listed and searched.
	Exclude picker.Exclude
	// Icons shows symbols of a Nerd Font for the kinds of files in the explorer.
	Icons bool
	// NoVerticalLines leaves no column for a line between views side by side, and
	// HorizontalLines leaves a row for one between those above each other.
	NoVerticalLines, HorizontalLines bool
	// ExplorerKeys shows below the tree of files what can be done there.
	ExplorerKeys bool
	// ExplorerWidth is how many columns the explorer has, or 0 for the usual.
	ExplorerWidth int
	// FollowSymlinks has what links lead to among them.
	FollowSymlinks bool
	// PreviewBelow has the preview of a picker below its list, and not beside it.
	PreviewBelow bool
	Folding      FoldingOptions
	// Git compares the documents with what git has of them.
	Git bool
	// GitAliases are short names for git commands. Those for "" are none.
	GitAliases map[string]string
	// Hex is how files are shown in hex.
	Hex hexdump.Layout
	// Tabs is when the open documents show above the views.
	Tabs ShowTabs
	// Languages are the settings for each, by name.
	Languages map[string]LanguageOptions
	// Servers are the language servers there are.
	Servers []lsp.Server
	// Completion is when to help with what is being typed.
	Completion CompletionOptions
	// Snippets are the user's.
	Snippets []snippet.Entry
	// Themes is what :theme chooses from, or nil.
	Themes Themes
	// Tutorial returns the path of the tutorial, which is there then. It is nil if there
	// is none.
	Tutorial func() (string, error)
	// Settings is where all of these come from, or nil.
	Settings Settings
}

// CompletionOptions is when to help with what is being typed.
type CompletionOptions struct {
	// Auto shows the menu without being asked, after Length characters of a word.
	Auto   bool
	Length int
	// Documentation shows what there is to say about what is chosen.
	Documentation bool
	SignatureHelp bool
	// Snippets has those of the user in the menu.
	Snippets bool
	// Paths has the names of files in the menu, and environment variables.
	Paths bool
	// Words has the words of the open buffers in it, after WordsLength characters of one.
	Words       bool
	WordsLength int
	// Replace has what is chosen take the place of the rest of the word too, after
	// the cursor. CommitCharacters puts it in also when a character is typed that
	// the server says can only come after it.
	Replace, CommitCharacters bool
}

// LanguageOptions is what to do with the files of a language.
type LanguageOptions struct {
	// FormatOnSave lays out the text when it is written, and OrganiseImports
	// adds and removes imports as needed.
	FormatOnSave, OrganiseImports bool
	// FormatOnType lays out what was just typed, where the server offers to.
	FormatOnType bool
	// Formatter is a program to lay it out with, and its arguments. Without one
	// it is the language server.
	Formatter []string
}

// Settings are the user's, in files.
type Settings interface {
	// Files returns the paths of all files that they are read from, which need not be there.
	Files() ([]string, error)
	// File returns the path of the file for a part of them, config or
	// languages, which is there.
	File(part string) (string, error)
	// Reload reads them again. If there is an error, those in use are still
	// right.
	Reload() (Options, error)
}

// Themes are the looks that the screen can have. The editor only knows their
// names.
type Themes interface {
	Names() []string
	Current() string
	// Use changes to another theme, or leaves things as they are if there is
	// an error.
	Use(name string) error
	// Colours returns what the settings can name.
	Colours() []ColourGroup
	// Save makes the current theme the one to start with.
	Save() error
}

// New returns an editor with an empty document. What is to be kept about
// files goes in store, or nowhere if it is nil.
func New(clip Clipboard, store *state.Store, options Options) *Editor {
	e := &Editor{
		store:     store,
		options:   options,
		keymap:    defaultKeymap(),
		registers: registers{values: map[rune][]string{}, clip: clip},
		repeats:   repeats{macros: map[rune][]input{}},
		histories: map[string][]string{},
		marks:     map[rune]*place{},
		messages:  make(chan Message, 64),
		now:       time.Now,
		openURL:   openURL,
	}
	e.registers.send = e.sender(context.Background())
	d := newDocument()
	e.docs = []*Document{d}
	e.view = &View{doc: d}
	e.splits = &split{view: e.view}
	e.views = e.splits.views()
	if store != nil {
		e.loadMarks()
	}
	return e
}

// Open shows a file, reading it if it is not open already.
func (e *Editor) Open(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for _, o := range e.docs {
		if o.path == path {
			e.show(o)
			return nil
		}
	}
	d, err := openDocument(path)
	if err != nil {
		return err
	}
	// The empty document there was to begin with has served its purpose once no other view has
	// it: what is typed there would be in a document that is not open.
	e.leavePanels()
	if first := e.docs[0]; first.path == "" && !first.fixed && first.text.Len() == 0 && !first.Modified() && !e.isElsewhere(first) {
		e.leavePlaces(first)
		e.docs = slices.Delete(e.docs, 0, 1)
	}
	e.docs = append(e.docs, d)
	e.configure(d)
	e.configureNew(d)
	e.restore(d)
	e.findPlaces(d)
	e.startFolds(d)
	e.inHexIfNotText(d)
	e.show(d)
	e.parse(d)
	d.home = e.home
	e.attach(d)
	e.sayOpened(d)
	return nil
}

// openBehind opens a file without going to it. It is for the caller to know that
// it is not open already.
func (e *Editor) openBehind(d *Document, home string) {
	e.docs = append(e.docs, d)
	e.configure(d)
	e.configureNew(d)
	e.restore(d)
	e.findPlaces(d)
	e.startFolds(d)
	e.inHexIfNotText(d)
	e.parse(d)
	d.home = home
	e.attach(d)
}

func (e *Editor) sayOpened(d *Document) {
	switch {
	case len(d.unsaved) > 0 || d.found.Elsewhere:
		e.sayFound(d)
	case !d.disk.exists:
		e.say("%s is a new file", d.Name())
	case d.hex != nil:
		e.say("%s is not text, so it is shown in hex: :xxd shows it as text", d.Name())
	case notText(d.text):
		e.say("%s is not text, but too large to show in hex (more than %d MB)", d.Name(), hexLimit>>20)
	}
}

// show puts a document in the view, where it was when last seen.
func (e *Editor) show(d *Document) {
	e.leavePanels()
	if e.view.doc == d {
		return
	}
	if !e.going && slices.Contains(e.docs, e.view.doc) {
		e.view.jumps.push(e.here())
	}
	if !e.view.isPanel() {
		e.last = e.view.doc
	}
	e.showIn(e.view, d)
	e.mode = Normal
	if len(d.unsaved) > 0 && !d.told { // it was opened without being shown
		e.sayFound(d)
	}
}

func (e *Editor) showIn(v *View, d *Document) {
	v.doc.sel, v.doc.top = v.sel, v.top
	v.doc, v.top, v.skip, v.left, v.lead, v.fillers = d, d.top, 0, 0, 0, nil
	e.setSelection(v, d.sel)
}

// View returns the view that keys go to.
func (e *Editor) View() *View { return e.view }

// Mode returns the mode.
func (e *Editor) Mode() Mode { return e.mode }

// Docs returns the open documents.
func (e *Editor) Docs() []*Document { return e.docs }

// Prompt returns the prompt being typed in, or nil.
func (e *Editor) Prompt() *Prompt { return e.prompt }

// Status returns the message to show, and whether it is an error.
func (e *Editor) Status() (msg string, isErr bool) {
	switch {
	case e.mistake == "" && e.status == "" && len(e.refused) > 0:
		return e.refusal(), true
	case e.mistake == "":
		return e.status, e.statusErr
	case e.status == "":
		return e.mistake, true
	}
	return e.status + "; " + e.mistake, true
}

// Pending returns the keys typed so far of a command that takes several.
func (e *Editor) Pending() string {
	var sb strings.Builder
	if e.count > 0 {
		fmt.Fprint(&sb, e.count)
	}
	for _, k := range e.pending {
		sb.WriteString(k.String())
	}
	return sb.String()
}

// Quit reports whether to leave the editor.
func (e *Editor) Quit() bool { return e.quit }

// Message is what work done on another goroutine came to. It has to be given
// to Handle.
type Message interface{ apply(*Editor) }

// Messages returns the channel that messages arrive on.
func (e *Editor) Messages() <-chan Message { return e.messages }

// Handle takes in a message.
func (e *Editor) Handle(m Message) {
	m.apply(e)
	e.followCompletion()
}

// TakeSuspend reports, once, that the process is to be suspended.
func (e *Editor) TakeSuspend() bool {
	s := e.suspend
	e.suspend = false
	return s
}

func (e *Editor) say(format string, args ...any) {
	e.status, e.statusErr, e.missed = fmt.Sprintf(format, args...), false, false
}

// miss says that what a command goes to or works on is not there. That is no mistake, but a
// macro stops at it: with a count that is larger than what there is, it is how it ends.
func (e *Editor) miss(format string, args ...any) {
	e.say(format, args...)
	e.missed = true
}

// clearStatus takes away what was said, when the user goes on.
func (e *Editor) clearStatus() {
	e.status, e.statusErr, e.missed, e.mistake = "", false, false, ""
}

// Fail shows an error that came from outside the editor.
func (e *Editor) Fail(err error) { e.fail(err) }

func (e *Editor) fail(err error) {
	if err != nil {
		e.status, e.statusErr = inOneLine(err.Error()), true
	}
}

// inOneLine returns what is in several lines as one, as errors that were joined are: there is
// only one line to show them in.
func inOneLine(s string) string {
	if !strings.Contains(s, "\n") {
		return s
	}
	var parts []string
	for line := range strings.Lines(s) {
		if line = strings.TrimSpace(line); line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, "; ")
}

// Resize sets the space there is for all the views, with their status lines and
// the tabs.
func (e *Editor) Resize(w, h int) {
	e.w, e.h = max(w, 1), max(h, 1)
	e.layout()
	for _, v := range e.views {
		v.follow(e.cursor(v))
	}
	e.followCompared()
	e.settlePicker()
	e.placeBoxes()
	e.keepUp()
	e.keepGit() // also before the first key
	e.keepFiles()
}

// setSelection changes the selection by anything but moving up and down.
func (e *Editor) setSelection(v *View, s edit.Selection) {
	v.sel, v.goals, v.byLine = s, nil, false
}

// headOf returns where motions of a range start from.
func (e *Editor) headOf(t text.Rope, r edit.Range) int {
	if e.mode == Insert {
		return r.Head
	}
	return r.Cursor(t)
}

// moveTo returns a range with its cursor moved to off. Select mode keeps the
// anchor where it is.
func (e *Editor) moveTo(t text.Rope, r edit.Range, off int) edit.Range {
	return r.MoveCursor(t, off, e.mode == Select)
}

func (e *Editor) key(k term.KeyEvent) {
	e.clearStatus()
	defer e.settle()
	e.stopAsking()
	if e.view.isExplorer() {
		e.explorer.want = "" // the cursor is to stay where this puts it
	}
	if h := e.hover; h != nil {
		switch k.String() {
		case "C-d", "C-f", "pagedown":
			h.scroll(max(h.rows()/2, 1))
			return
		case "C-u", "C-b", "pageup":
			h.scroll(-max(h.rows()/2, 1))
			return
		}
		e.hover = nil
		if k.String() == "esc" {
			e.blamed = nil
			return
		}
	}
	switch {
	case e.picker != nil:
		e.pickerKey(k)
		return
	case e.starting() && e.idle() && e.startKey(k):
		return
	case e.prompt != nil:
		e.prompt.key(e, k)
		return
	case e.onChar != nil:
		f := e.onChar
		e.onChar, e.labels, e.charHints, e.pending, e.registers.chosen = nil, nil, nil, nil, 0
		switch e.char = k.Text; k.Key {
		case term.Key{Code: term.KeyEnter}:
			e.char = "\n"
		case term.Key{Code: term.KeyTab}:
			e.char = "\t"
		}
		if e.char != "" {
			f([]rune(e.char)[0])
		}
		if e.onChar == nil && e.registers.chosen == 0 { // or it is for the next command
			e.count = 0
		}
		return
	}

	if e.mode != Insert && e.node == nil && k.Mod == 0 && (k.Code >= '1' && k.Code <= '9' || k.Code == '0' && e.count > 0) {
		e.count = min(e.count*10+int(k.Code-'0'), 1_000_000)
		return
	}
	if e.view.isQuicklist() && e.node == nil && e.mode != Insert && k.String() == "ret" {
		e.count = 0
		e.repeats.skip = true
		e.jump(e.openQuick)
		return
	}
	if c := explorerKeys[k.String()]; c != "" && e.view.isExplorer() && e.node == nil && e.mode != Insert {
		e.count, e.registers.chosen = 0, 0
		e.run(commands[c])
		return
	}
	node := e.node
	if node == nil {
		node = e.keymap[e.mode]
	}
	next := node.next[k.Key]
	switch {
	case next == nil:
		if e.mode == Insert && e.node == nil && k.Text != "" {
			e.typeOver()
			e.typeText(k.Text)
		}
	case next.next != nil:
		e.node = next
		e.pending = append(e.pending, k.Key)
		return
	default:
		e.node = nil
		e.pending = append(e.pending, k.Key) // shown if it wants a character
		if e.mode == Insert && e.overtypes(next.command.Name) {
			break
		}
		e.run(next.command)
		if e.onChar != nil {
			return
		}
	}
	e.node, e.pending, e.count, e.registers.chosen = nil, nil, 0, 0
}

func (e *Editor) pasted(s string) {
	e.clearStatus()
	defer e.settle()
	e.stopAsking()
	e.hover = nil
	if e.picker != nil {
		e.picker.prompt.insert(e, strings.ReplaceAll(s, "\n", " "))
		return
	}
	if e.prompt != nil {
		e.prompt.insert(e, strings.ReplaceAll(s, "\n", " "))
		return
	}
	e.onChar, e.labels, e.charHints, e.node, e.pending, e.count = nil, nil, nil, nil, nil, 0
	e.typedWord = false
	if e.mode == Insert {
		e.typeOver()
		e.insertText(s)
	} else {
		e.paste([]string{s}, pasteAfter)
	}
}

// settle brings everything into order after something was done.
func (e *Editor) settle() {
	e.copyLinked()
	e.splitStop()
	v := e.view
	if v.doc.seen != e.seen || e.seen == 0 {
		e.seen++
		v.doc.seen = e.seen
	}
	for _, d := range e.docs {
		if d.hex != nil && (e.mode != Insert || d != v.doc) {
			e.layOut(d) // as part of the step that it belongs to
		}
	}
	if e.mode != Insert {
		// Only insert mode has cursors between characters.
		v.sel = v.sel.Transform(func(r edit.Range) edit.Range { return r.Block(v.doc.text) })
		v.doc.history.Checkpoint()
	}
	if v.isExplorer() && e.mode == Normal {
		e.toNames(v, false)
	}
	if !e.starting() {
		e.start = nil // it does not come back
	}
	e.openAtCursors(v)
	e.drawQuicklist(false)
	e.layout()
	v = e.view // which is another if what it compared has ended
	v.follow(e.cursor(v))
	e.followCompared()
	for _, d := range e.docs {
		e.parse(d)
	}
	if e.blameHere() == nil {
		e.blamed = nil // coming back to the line begins anew
	}
	e.askNext()
	e.settlePicker()
	e.placeBoxes()
	e.keepUp()
	e.keepGit()
	e.keepFiles()
	e.findUses()
	e.findLinked()
}

// placeBoxes gives what is shown beside the cursor its place.
func (e *Editor) placeBoxes() {
	if f := e.fill; f != nil && (e.mode != Insert || f.view != e.view || f.doc != e.view.doc) {
		e.fill = nil
	}
	e.placeHover()
	if c := e.completion; c != nil && c.view == e.view && c.doc == e.view.doc {
		e.placeCompletion()
	}
	if e.signature.doc == e.view.doc {
		e.placeSignature()
	}
}

// runs returns the count typed, or 1.
func (e *Editor) times() int { return max(e.count, 1) }

// apply makes a change to the view's document, with the selection there is to
// be afterwards.
func (e *Editor) apply(c edit.ChangeSet, after edit.Selection) {
	v := e.view
	if v.doc.fixed && !c.Empty() {
		e.fail(v.whyFixed())
		return
	}
	// Nothing is to be written or undone then. In hex a dot can come to stand for itself.
	if !c.Empty() && v.doc.hex == nil && c.Same(v.doc.text) {
		c, e.repeats.same = edit.ChangeSet{}, true
	}
	if !c.Empty() {
		v.doc.history.Record(e.now(), v.doc.text, c, v.sel, after)
		e.repeats.added += c.Added()
	}
	e.linked.typing = true
	e.put(edit.Transaction{Changes: c, Selection: after})
	e.linked.typing = false
}

// put makes a change that the history knows of already.
func (e *Editor) put(t edit.Transaction) {
	v := e.view
	if !t.Changes.Empty() {
		e.changeDoc(v.doc, t.Changes)
	}
	e.setSelection(v, t.Selection)
}

// changeDoc makes a change to a document, and keeps the views of it where they
// are in the text.
func (e *Editor) changeDoc(d *Document, c edit.ChangeSet) {
	e.edits++
	old := d.text
	d.change(c)
	for _, s := range d.servers {
		e.changedFor(s, d)
	}
	e.linked.change(d, c)
	d.changeDiagnostics(old, c)
	d.tellChange(old, c)
	e.movePlaces(d, c)
	e.changeAhead(d, c)
	for _, v := range e.views {
		if v.doc != d {
			continue
		}
		if v != e.view {
			v.top = d.text.Line(c.MapPos(old.LineStart(v.top), edit.After))
		}
		e.setSelection(v, v.sel.Map(c))
	}
}

// change makes one change for each range. f gives the change for a range,
// and the range to select where its text starts at a new offset. The changes
// must be in the order of the ranges.
func (e *Editor) change(f func(i int, r edit.Range) (edit.Change, func(at int) edit.Range)) {
	v := e.view
	ranges := v.sel.Ranges()
	changes := make([]edit.Change, len(ranges))
	after := make([]edit.Range, len(ranges))
	moved := 0 // how far the changes so far have moved what is after them
	for i, r := range ranges {
		c, sel := f(i, r)
		changes[i] = c
		after[i] = sel(c.From + moved)
		moved += len(c.Text) - (c.To - c.From)
	}
	c, err := edit.NewChangeSet(v.doc.text.Len(), changes...)
	if err != nil {
		e.fail(err)
		return
	}
	e.apply(c, edit.Select(v.sel.PrimaryIndex(), after...))
}

// changeLines makes changes that do not go with the ranges one to one. The
// selection moves along with the text.
func (e *Editor) changeLines(changes []edit.Change) {
	v := e.view
	c, err := edit.NewChangeSet(v.doc.text.Len(), changes...)
	if err != nil {
		e.fail(err)
		return
	}
	e.apply(c, v.sel.Map(c))
}

// registers hold what was yanked, one value for each range there was.
type registers struct {
	values map[rune][]string
	chosen rune // by ", for the next command, or 0
	clip   Clipboard
	system // what clip is busy with
}

const (
	defaultRegister   = '"'
	searchRegister    = '/'
	blackHole         = '_'
	clipboardRegister = '+'
)

// take returns the register to use, and forgets that it was chosen.
func (r *registers) take() rune {
	name := r.chosen
	r.chosen = 0
	if name == 0 {
		return defaultRegister
	}
	return name
}

func (r *registers) write(name rune, values []string) error {
	if name == blackHole {
		return nil
	}
	r.values[name] = values
	if name == clipboardRegister {
		return r.copy(asLines(values))
	}
	return nil
}

func (r *registers) read(name rune) ([]string, error) {
	if name == clipboardRegister {
		return r.fromClipboard()
	}
	return r.values[name], nil
}

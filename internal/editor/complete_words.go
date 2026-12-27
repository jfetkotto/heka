package editor

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

const (
	// maxWords is how many words there are to choose from at most. Nobody goes through more, and
	// each key that is typed has to.
	maxWords = 1000
	// maxWord is how long one can be, in bytes. What is longer is data, such as an image.
	maxWord = 200
	// wordReach is how far from the cursor words are looked for in a document, either way, and
	// allReach how much of all documents is gone through. It takes a worker some 2 ms for each
	// MB, for each word that is typed.
	wordReach = 4 << 20
	allReach  = 16 << 20
)

// serversFirst is how long words wait for a server that has not said anything yet. What it knows
// goes above them, and a menu that changes as soon as it is there is hard to read. gopls takes
// 100 ms if there is much to find. It is replaced in tests.
var serversFirst = 200 * time.Millisecond

// wordList is what the open buffers have for a word that is being typed.
type wordList struct {
	typed string // what there was of it when they were looked through
	cut   bool   // whether there is more than what is in the list
	items []*CompletionItem
}

// covers reports whether all that there is for what is typed now is in the list.
func (l *wordList) covers(typed string) bool {
	return l != nil && (typed == l.typed || !l.cut && strings.HasPrefix(typed, l.typed))
}

// wordItems returns the words of the open buffers that go with what is typed, and looks for them
// if need be. others is what there is from elsewhere, which they go below.
func (e *Editor) wordItems(c *Completion, wordEnd int, others []*CompletionItem) (out []*CompletionItem) {
	at := c.view.sel.Primary().Head
	if !e.options.Completion.Words || c.doc.hex != nil || at <= c.start {
		return nil
	}
	typed := c.doc.text.Text(c.start, at)
	first, _ := utf8.DecodeRuneInString(typed)
	enough := c.byKey || utf8.RuneCountInString(typed) >= e.options.Completion.WordsLength
	if !enough || unicode.IsDigit(first) || wordBefore(typed) > 0 { // or it is not one word any more
		return nil
	}
	if !c.searching && !c.words.covers(typed) {
		e.findWords(c, typed, wordEnd)
	}
	// Where it is known what there can be, words from elsewhere are none of that.
	known := c.isMember() && slices.ContainsFunc(c.lists, func(l *completionList) bool { return len(l.items) > 0 }) ||
		slices.ContainsFunc(others, func(it *CompletionItem) bool { return it.path })
	if c.words == nil || !c.settled || known {
		return nil
	}
	there := map[string]bool{} // whether there is an item for it already
	for _, it := range c.words.items {
		rank, ok := completionRank(typed, it.Text)
		if !ok || it.Text == typed {
			continue
		}
		it.from, it.to, it.over, it.rank = c.start, at, wordEnd, rank
		out = append(out, it)
		there[it.Text] = false
	}
	for _, it := range others {
		for _, name := range [...]string{it.Label, it.Filter, it.Text} {
			if _, ok := there[name]; ok {
				there[name] = true
			}
		}
	}
	out = slices.DeleteFunc(out, func(it *CompletionItem) bool { return there[it.Text] })
	slices.SortStableFunc(out, func(a, b *CompletionItem) int { return cmp.Compare(a.rank, b.rank) })
	for _, it := range out {
		// They stay in this order, below all but what only has the letters of it here and there.
		it.rank = max(it.rank, 2)
	}
	return out
}

// isMember reports whether the word being typed is the name of something in what is before it, as
// in a.b, a->b and a::b. A server that has any names there has all of them.
func (c *Completion) isMember() bool {
	before := c.doc.text.Text(max(c.start-2, 0), c.start)
	return strings.HasSuffix(before, ".") || before == "->" || before == "::"
}

// waitedEnough comes when the servers have had the time to say what goes above the words.
type waitedEnough struct{ c *Completion }

func (m waitedEnough) apply(e *Editor) {
	if e.completion == m.c && !m.c.settled {
		m.c.settled = true
		e.updateCompletion()
	}
}

// findWords looks through the open buffers. That can be a lot, so it is not done here and now.
func (e *Editor) findWords(c *Completion, typed string, wordEnd int) {
	here := wordPlace{text: c.doc.text, from: c.start, to: wordEnd}
	for _, r := range c.view.sel.Ranges() {
		here.cursors = append(here.cursors, r.Head)
	}
	places := []wordPlace{here}
	docs := slices.Clone(e.docs)
	slices.SortStableFunc(docs, func(a, b *Document) int { return cmp.Compare(b.seen, a.seen) })
	for _, d := range docs {
		if d == c.doc || d.hex != nil {
			continue
		}
		sel := d.sel
		if v := e.viewOf(d); v != nil {
			sel = v.sel
		}
		at := min(sel.Primary().Head, d.text.Len())
		places = append(places, wordPlace{text: d.text, from: at, to: at})
	}
	c.searching = true
	ctx, send, anywhere := c.ctx, e.sender(c.ctx), c.byKey
	worker.Go(func() { send(wordsFound{c, wordsAround(ctx, places, typed, anywhere)}) })
}

type wordsFound struct {
	c    *Completion
	list *wordList
}

func (m wordsFound) apply(e *Editor) {
	if e.completion != m.c {
		return
	}
	m.c.searching = false
	m.c.words = m.list
	e.updateCompletion()
	e.nothingToComplete()
}

// wordPlace is where to look for words in a text: around a word that is being typed, or else around
// a line, if that is none.
type wordPlace struct {
	text     text.Rope
	from, to int
	cursors  []int // in order. What they are at is being typed as well
}

// foundWord is a word of a text.
type foundWord struct {
	text  string
	rank  int // how well it goes with what is typed
	place int // which of the places it was found around
	far   int // how far from there
}

// wordsAround returns the words that go with what is typed, those that go best with it first, and
// of those the nearest. They begin with it, or have it anywhere.
func wordsAround(ctx context.Context, places []wordPlace, typed string, anywhere bool) *wordList {
	list := &wordList{typed: typed}
	var all []foundWord
	index := map[string]int{} // in all
	var many [4]int           // of each rank
	left := allReach
	for i, p := range places {
		if p.from == p.to {
			p.from = p.text.LineStart(p.text.Line(p.from)) // a word can be on both sides of it
			p.to = p.from
		}
		add := func(from int, word string, far int) {
			if len(word) < len(typed) || word == typed || !anywhere && !strings.EqualFold(word[:len(typed)], typed) {
				return
			}
			if n, ok := index[word]; ok {
				if w := &all[n]; w.place == i {
					w.far = min(w.far, far)
				}
				return
			}
			rank, ok := completionRank(typed, word)
			if first, _ := utf8.DecodeRuneInString(word); !ok || unicode.IsDigit(first) {
				return
			}
			if n, _ := slices.BinarySearch(p.cursors, from); n < len(p.cursors) && p.cursors[n] <= from+len(word) {
				return
			}
			if many[rank] == maxWords {
				list.cut = true
				return
			}
			many[rank]++
			index[word] = len(all)
			all = append(all, foundWord{word, rank, i, far})
		}
		// Both ways at once, so that the nearest are there if there are too many. Of two that are
		// as near, the one above goes first, as names mostly come from there.
		above, below := wordReader{text: p.text, at: p.from, back: true}, wordReader{text: p.text, at: p.to}
		for reach := min(2*wordReach, left); reach > 0 && many[0] < maxWords && ctx.Err() == nil; {
			n := above.next(func(from int, word string) { add(from, word, p.from-from-len(word)) })
			n += below.next(func(from int, word string) { add(from, word, from-p.to) })
			if n == 0 {
				break
			}
			reach, left = reach-n, left-n
		}
	}
	slices.SortStableFunc(all, func(a, b foundWord) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(a.place, b.place), cmp.Compare(a.far, b.far))
	})
	if len(all) >= maxWords {
		all, list.cut = all[:maxWords], true
	}
	for _, w := range all {
		list.items = append(list.items, &CompletionItem{
			Completion: lsp.Completion{Label: w.text, Text: w.text, Filter: w.text, Kind: "word"},
			word:       true, resolved: true,
		})
	}
	return list
}

// wordReader goes through the words of a text from a place on, one piece of the rope at a time.
type wordReader struct {
	text     text.Rope
	at       int // how far it has come
	back     bool
	from, to int      // of the word that the last piece ends in, as it can go on in the next
	runs     [][2]int // kept to be used again
}

// next calls f with the words of the next piece. It returns how long that is, or 0 at the end.
func (r *wordReader) next(f func(from int, word string)) int {
	var s string
	start := r.at
	if !r.back && r.at < r.text.Len() {
		s, start = r.text.Chunk(r.at)
		s, start = s[r.at-start:], r.at
		r.at += len(s)
	} else if r.back && r.at > 0 {
		s, start = r.text.Chunk(r.at - 1)
		s = s[:r.at-start]
		r.at = start
	}
	end := start + len(s)
	give := func(from, to int) {
		if from == to || to-from > maxWord {
			return
		}
		var word string
		if from >= start && to <= end {
			word = s[from-start : to-start]
		} else {
			word = r.text.Text(from, to)
		}
		if word = word[markBefore(word):]; word != "" {
			f(to-len(word), word)
		}
	}
	r.runs = wordRuns(r.runs[:0], s)
	if r.back {
		slices.Reverse(r.runs)
	}
	for _, run := range r.runs {
		from, to := start+run[0], start+run[1]
		switch {
		case !r.back && r.from < r.to && from == r.to:
			r.to = to
		case r.back && r.from < r.to && to == r.from:
			r.from = from
		default:
			give(r.from, r.to)
			r.from, r.to = from, to
		}
	}
	if goesOn := s != "" && (r.back && r.from == start || !r.back && r.to == end); !goesOn {
		give(r.from, r.to)
		r.from, r.to = 0, 0
	}
	return len(s)
}

// markBefore returns how much of the start of a word goes with what is before it: see wordBefore.
func markBefore(word string) int {
	if word[0] < utf8.RuneSelf {
		return 0
	}
	return len(word) - len(strings.TrimLeftFunc(word, unicode.IsMark))
}

// wordRuns appends where the words in a text begin and end.
func wordRuns(runs [][2]int, s string) [][2]int {
	from := -1
	for i := 0; i < len(s); {
		in, n := asciiWord[s[i]], 1
		if s[i] >= utf8.RuneSelf {
			var c rune
			c, n = utf8.DecodeRuneInString(s[i:])
			in = classify(c) == wordChar
		}
		if in && from < 0 {
			from = i
		} else if !in && from >= 0 {
			runs, from = append(runs, [2]int{from, i}), -1
		}
		i += n
	}
	if from >= 0 {
		runs = append(runs, [2]int{from, len(s)})
	}
	return runs
}

// asciiWord has what classify says of the ASCII characters, which nearly all are, to look it up.
var asciiWord = func() (in [utf8.RuneSelf * 2]bool) {
	for c := range rune(utf8.RuneSelf) {
		in[c] = classify(c) == wordChar
	}
	return in
}()

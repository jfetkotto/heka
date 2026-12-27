package editor

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/snippet"
	"github.com/jfetkotto/heka/internal/text"
)

var wordHelp = CompletionOptions{Auto: true, Length: 2, Documentation: true, Words: true, WordsLength: 3}

func TestCompleteWords(t *testing.T) {
	for _, c := range []struct{ name, files, before, typed, want string }{
		{"of this buffer", "a=\naxi_valid\n", "", "axi", "axi_valid"},
		{"of another one", "b=axi_valid|a=", "", "axi", "axi_valid"},
		{"the nearest first", "a=axi_1\naxi_2\n\nand axi_3\naxi_4\n", "3gg", "axi", "axi_2 axi_3 axi_1 axi_4"},
		{"the nearest place of each", "a=axi_1 axi_2\n\naxi_3 axi_1", "2gg", "axi", "axi_2 axi_3 axi_1"},
		{"this buffer first, then the last seen", "c=axi_c|b=axi_b|a=\naxi_a", "", "axi", "axi_a axi_b axi_c"},
		{"around the last place in the others", "b=axi_1\n1\n2\n3\n4\naxi_2 axi_3\n|a=", ":open b<ret>ge:open a<ret>", "axi", "axi_2 axi_3 axi_1"},
		{"each once", "b=axi_b axi_a|a=\naxi_a axi_a", "", "axi", "axi_a axi_b"},
		{"after three characters", "a=\naxi_valid", "", "ax", ""},
		{"still with more of them", "a=\naxi_valid axi_ready", "", "axi_v", "axi_valid"},
		{"none that is there already", "a=\naxi", "", "axi", ""},
		{"none in the middle of a word", "a=\nmaxi", "", "axi", ""},
		{"not what it is a part of", "a=axi_valid axi_ready", "", "axi", "axi_ready"},
		{"in another case, after the same", "a=\nFIFO_DEPTH fifo_full Fifo", "", "fifo", "fifo_full FIFO_DEPTH Fifo"},
		{"in the right case", "a=\nfifoEmpty", "", "fifoempty", "fifoEmpty"},
		{"no numbers", "a=\n123_456 1234", "", "123", ""},
		{"with accents", "a=\nétat étage été", "", "éta", "état étage"},
		{"with marks", "a=\ne\u0301tat ❤\ufe0fe\u0301tage", "", "e\u0301ta", "e\u0301tat e\u0301tage"},
		{"after a dot", "a=\nvalid valiant", "", "x.val", "valid valiant"},
		{"after something else", "a=\naxi_valid", "", "(axi", "axi_valid"},
		{"not in data", "a=\naxi" + strings.Repeat("x", maxWord) + " axi_1", "", "axi", "axi_1"},
		{"not for a number", "a=\nx123_4", "", "x.123", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := strings.Split(c.files, "|")
			project(t, files...)
			e := newTest(t, "#[x|]#")
			e.options.Completion = wordHelp
			for _, f := range files {
				name, _, _ := strings.Cut(f, "=")
				feed(t, e, ":open "+name+"<ret>")
			}
			feed(t, e, c.before+"i")
			typing(t, e, c.typed)
			wantMenu(t, e, c.want)
			if msg, _ := e.Status(); strings.Contains(msg, "nothing") {
				t.Errorf("it says %q without being asked", msg)
			}
		})
	}
}

// What is done with a word is what is done with all else in the menu.
func TestChooseWord(t *testing.T) {
	e := newTest(t, "#[\n|]#axi_valid axi_ready valid_axi\n")
	e.Resize(100, 30)
	e.options.Completion = wordHelp
	reset := func() { feed(t, e, "<esc>%diaxi_valid axi_ready valid_axi<ret>") }

	reset()
	typing(t, e, "axi")
	typing(t, e, "<tab>")
	wantMenu(t, e, "[axi_ready] axi_valid")
	if e.Completion().About() != nil {
		t.Error("there is something to say about a word")
	}
	if it := e.Completion().items[0]; it.Kind != "word" {
		t.Errorf("it is a %q", it.Kind)
	}
	typing(t, e, "<ret>, ")
	wantDoc(t, e, "axi_valid axi_ready valid_axi\naxi_ready, ")
	// It is repeated as it was put in, whatever there is by then.
	feed(t, e, "<esc>")
	typing(t, e, "o")
	feed(t, e, "<esc>.")
	wantDoc(t, e, "axi_valid axi_ready valid_axi\naxi_ready, \n\n")

	// The rest of the word stays or goes.
	for key, want := range map[string]string{"<C-y>": "axi_validbar", "<A-ret>": "axi_valid"} {
		reset()
		feed(t, e, "bar<left><left><left>")
		typing(t, e, "axi_v")
		wantMenu(t, e, "axi_valid")
		typing(t, e, key)
		wantDoc(t, e, "axi_valid axi_ready valid_axi\n"+want)
	}

	// Less of the word can become more, and it is no word of its own then.
	reset()
	typing(t, e, "axi_v")
	wantMenu(t, e, "axi_valid")
	typing(t, e, "<backspace>")
	wantMenu(t, e, "axi_ready axi_valid")
	typing(t, e, "<backspace><backspace>")
	wantMenu(t, e, "") // it is too little
	typing(t, e, "i")
	wantMenu(t, e, "axi_ready axi_valid")

	// A key asks for them at once, and for those that have it anywhere. They stay as more is typed.
	reset()
	typing(t, e, "a")
	wantMenu(t, e, "")
	typing(t, e, "<C-x>")
	wantMenu(t, e, "axi_ready axi_valid valid_axi")
	typing(t, e, "xi")
	wantMenu(t, e, "axi_ready axi_valid valid_axi")
	feed(t, e, "<esc>%diba_ac b_d ac_d xac a_ac<ret>")
	typing(t, e, "a<C-x>")
	wantMenu(t, e, "a_ac ac_d xac ba_ac")
	typing(t, e, "c")
	wantMenu(t, e, "ac_d a_ac xac ba_ac") // only the first still begins with it
	reset()
	typing(t, e, "zz<C-x>")
	if msg, _ := e.Status(); offered(e) != "" || msg != "there is nothing that this could become" {
		t.Errorf("there is %q, and it says %q", offered(e), msg)
	}

	// With several cursors, what is typed at the others is no word either.
	feed(t, e, "<esc>%diaxi_valid<ret>bar<ret>bar<esc>")
	feed(t, e, "gg2jghC<esc>")
	feed(t, e, "%sbar<ret>i")
	typing(t, e, "axi")
	wantDoc(t, e, "axi_valid\naxibar\naxibar")
	wantMenu(t, e, "axi_valid")
	typing(t, e, "<A-ret>")
	wantDoc(t, e, "axi_valid\naxi_valid\naxi_valid")

	reset()
	e.options.Completion.Words = false
	typing(t, e, "axi")
	wantMenu(t, e, "")
}

// The digits of a dump are none, neither to choose nor to be completed.
func TestNoWordsOfBytes(t *testing.T) {
	e := inHex(t, "\xab\xcd\xab\xcd", "")
	e.options.Completion = wordHelp
	if err := os.WriteFile("b", []byte("abcdef_1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":open b<ret>o")
	typing(t, e, "abc")
	wantMenu(t, e, "abcdef_1")
	feed(t, e, "<esc>:open a<ret>i")
	typing(t, e, "abc")
	wantMenu(t, e, "")
}

func TestWordsAndServers(t *testing.T) {
	project(t, "go.mod=", "a.go=foo_word\nbar_word\nxfoo\n\n")
	e := withServers(t, testServer())
	e.options.Completion = allHelp
	e.options.Completion.Words, e.options.Completion.WordsLength = true, 3
	e.options.Snippets = []snippet.Entry{{Prefix: "foo_snip", Body: "x"}}
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	reset := func() { feed(t, e, "<esc>%difoo_word<ret>foo_call<ret>FooWord<ret>") }

	// They go below all of a server's but what only has the letters here and there, and are not
	// there twice.
	answer(s, "textDocument/completion", `[{"label":"foo_z"},{"label":"FOO_Z"},{"label":"a_foo"},{"label":"f_o_o"},{"label":"foo_call(a, b)","filterText":"foo_call"}]`)
	reset()
	typing(t, e, "foo")
	wantMenu(t, e, "foo_call(a, b) foo_snip foo_z FOO_Z a_foo foo_word FooWord f_o_o")

	// What is after a dot a server knows, if it says so.
	reset()
	typing(t, e, "x.foo")
	wantMenu(t, e, "foo_call(a, b) foo_z FOO_Z a_foo f_o_o")
	answer(s, "textDocument/completion", `[]`)
	reset()
	typing(t, e, "x.foo")
	wantMenu(t, e, "foo_call foo_word FooWord")
}

// What is after a dot is one of the names that a server has there, if it has any. It can have more
// than it said, so words are not there while it is asked, or they would only go again. Once it
// has none they stay, and do not come and go with each key.
func TestWordsAfterDot(t *testing.T) {
	project(t, "go.mod=", "a.go=foo_word\n\n")
	e := withServers(t, testServer())
	e.options.Completion = allHelp
	e.options.Completion.Words, e.options.Completion.WordsLength = true, 3
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	answer(s, "textDocument/completion", `{"isIncomplete":true,"items":[{"label":"foobar"}]}`)
	feed(t, e, "jix")
	typing(t, e, ".")
	typing(t, e, "foo")
	wantMenu(t, e, "foobar")
	for _, c := range []struct{ key, during, after string }{{"_", "", "foo_word"}, {"w", "foo_word", "foo_word"}} {
		for range 3 {
			s.client.Notify("test/slow", nil) // a tenth of a second
		}
		answer(s, "textDocument/completion", `{"isIncomplete":true,"items":[]}`)
		feed(t, e, c.key)
		m := e.completion
		until(t, e, "looked through", func() bool { return !m.searching })
		if got := offered(e); got != c.during && m.waiting > 0 {
			t.Errorf("after %s, while the server is asked, there is %q, want %q", c.key, got, c.during)
		}
		until(t, e, "completed", func() bool { return m.waiting == 0 })
		wantMenu(t, e, c.after)
	}
}

// Where the name of a file is being typed it is one of those, and only else a word.
func TestWordsAndPaths(t *testing.T) {
	project(t, "lib/axi_pkg.sv=", "a=\naxi_valid")
	e := newTest(t, "#[x|]#")
	e.Resize(100, 30)
	e.options.Completion = allHelp
	e.options.Completion.Words, e.options.Completion.WordsLength = true, 3
	feed(t, e, ":open a<ret>i")
	typing(t, e, "lib/")
	typing(t, e, "axi")
	wantMenu(t, e, "axi_pkg.sv")
	typing(t, e, "_v")
	wantMenu(t, e, "axi_valid")
	typing(t, e, "alid axi")
	wantMenu(t, e, "axi_valid")
}

// What is typed in a comment is mostly prose, for which the menu does not open by itself.
func TestWordsInComments(t *testing.T) {
	project(t, "a.go=\nvar axi_valid = 1 // axi_ready\n")
	e := newTest(t, "#[x|]#")
	e.Resize(100, 30)
	e.options.Completion = wordHelp
	feed(t, e, ":open a.go<ret>i// ")
	until(t, e, "parsed", func() bool { return !e.view.doc.syntax.parsing })
	typing(t, e, "axi")
	wantMenu(t, e, "")
	typing(t, e, "<C-x>")
	wantMenu(t, e, "axi_valid axi_ready")
	typing(t, e, "_r")
	wantMenu(t, e, "axi_ready")
}

// A menu does not open with words to have something else above them a moment later, unless a
// server takes its time.
func TestWordsWaitForServers(t *testing.T) {
	project(t, "go.mod=", "a.go=foo_word\n\n")
	e := withServers(t, testServer())
	e.options.Completion = allHelp
	e.options.Completion.Words, e.options.Completion.WordsLength = true, 3
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	defer func(d time.Duration) { serversFirst = d }(serversFirst)
	// after types foo in a new line while the server is busy, and returns once there are words.
	after := func(wait time.Duration) *Completion {
		serversFirst = wait
		e.options.Completion.Auto = false
		feed(t, e, "<esc>%difoo_word<ret>foo")
		e.options.Completion.Auto = true
		for range 5 {
			s.client.Notify("test/slow", nil) // a tenth of a second
		}
		feed(t, e, "<C-x>")
		until(t, e, "looked through", func() bool { return !e.completion.searching })
		return e.completion
	}
	answer(s, "textDocument/completion", `{"isIncomplete":true,"items":[{"label":"foobar"}]}`)
	c := after(time.Hour)
	wantMenu(t, e, "")
	until(t, e, "completed", func() bool { return c.waiting == 0 })
	wantMenu(t, e, "foobar foo_word")
	// They stay while it is asked for more.
	feed(t, e, "_")
	if c.waiting == 0 {
		t.Error("it is not asked for more")
	}
	wantMenu(t, e, "foo_word")

	c = after(time.Millisecond)
	until(t, e, "tired of waiting", func() bool { return offered(e) != "" })
	wantMenu(t, e, "foo_word")
	feed(t, e, "<C-n>")
	until(t, e, "completed", func() bool { return c.waiting == 0 })
	wantMenu(t, e, "foobar [foo_word]")
}

// If there are more words than are of any use, the nearest are there, and the others come as more
// is typed.
func TestTooManyWords(t *testing.T) {
	e := newTest(t, "#[\n|]#")
	e.options.Completion = wordHelp
	var sb strings.Builder
	for i := range 3 * maxWords {
		fmt.Fprintf(&sb, "axi_%05d\n", i)
	}
	e.HandlePaste(sb.String() + "axi_zebra\n")
	feed(t, e, "ggi")
	typing(t, e, "axi")
	items := e.completion.items
	if n := len(items); n != maxWords || items[0].Text != "axi_00000" || items[n-1].Text != fmt.Sprintf("axi_%05d", n-1) {
		t.Fatalf("there are %d words from %s to %s", n, items[0].Text, items[n-1].Text)
	}
	typing(t, e, "_")
	typing(t, e, "z")
	wantMenu(t, e, "axi_zebra")
	typing(t, e, "<backspace>0")
	typing(t, e, "29")
	if n := len(e.completion.items); n != 100 {
		t.Errorf("there are %d words with 029, and not 100", n)
	}
}

// Words are where a simple search finds them, however the text is cut into pieces.
func TestWordsAround(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	parts := []string{"a", "b", "A", "B", "_", "é", "É", "\u0301", "1", "ab", "aB", "ba", " ", " ", "\n", ".", "❤\ufe0f", "漢", strings.Repeat("ab", 150)}
	random := func(n int) string {
		var sb strings.Builder
		for sb.Len() < n {
			sb.WriteString(parts[r.IntN(len(parts)-1+r.IntN(20)/19)]) // the last is rare
		}
		return sb.String()
	}
	boundary := func(t text.Rope, at int) int {
		for at < t.Len() && !utf8.RuneStart(t.Byte(at)) {
			at++
		}
		return at
	}
	for n := range 400 {
		var places []wordPlace
		for i := range 1 + r.IntN(3) {
			x := text.New(random(r.IntN(6000)))
			for range r.IntN(30) {
				from := boundary(x, r.IntN(x.Len()+1))
				x = x.Replace(from, boundary(x, min(from+r.IntN(300), x.Len())), random(r.IntN(100)))
			}
			from := boundary(x, r.IntN(x.Len()+1))
			p := wordPlace{text: x, from: from, to: from}
			if i == 0 {
				p.to = boundary(x, min(from+r.IntN(5), x.Len()))
				for range r.IntN(4) {
					p.cursors = append(p.cursors, boundary(x, r.IntN(x.Len()+1)))
				}
				slices.Sort(p.cursors)
			}
			places = append(places, p)
		}
		typed, anywhere := []string{"a", "ab", "A", "é", "b_", "a1"}[r.IntN(6)], r.IntN(2) == 0
		want := simpleWords(places, typed, anywhere)
		got := wordsAround(context.Background(), places, typed, anywhere)
		if got.cut || len(got.items) != len(want) {
			t.Fatalf("%d: for %q there are %d words, cut %v, want %d", n, typed, len(got.items), got.cut, len(want))
		}
		var last foundWord
		for i, it := range got.items {
			w, ok := want[it.Text]
			if !ok {
				t.Fatalf("%d: for %q there is %q", n, typed, it.Text)
			}
			if i > 0 && cmp.Or(cmp.Compare(last.rank, w.rank), cmp.Compare(last.place, w.place), cmp.Compare(last.far, w.far)) > 0 {
				t.Fatalf("%d: for %q, %+v is before %+v", n, typed, last, w)
			}
			last = w
		}
	}
}

// simpleWords is wordsAround without what makes it fast.
func simpleWords(places []wordPlace, typed string, anywhere bool) map[string]foundWord {
	out := map[string]foundWord{}
	for i, p := range places {
		s, from, to := p.text.String(), p.from, p.to
		if from == to {
			from = strings.LastIndexByte(s[:from], '\n') + 1
			to = from
		}
		look := func(base int, part string, far func(from, to int) int) {
			for at := 0; at < len(part); {
				rest := strings.TrimLeftFunc(part[at:], func(c rune) bool { return classify(c) != wordChar })
				end := len(part) - len(strings.TrimLeftFunc(rest, func(c rune) bool { return classify(c) == wordChar }))
				run := part[len(part)-len(rest) : end]
				word := strings.TrimLeftFunc(run, unicode.IsMark)
				at = end
				start := base + end - len(word)
				rank, ok := completionRank(typed, word)
				first, _ := utf8.DecodeRuneInString(word)
				typedToo := slices.ContainsFunc(p.cursors, func(at int) bool { return start <= at && at <= start+len(word) })
				if !ok || word == "" || word == typed || len(run) > maxWord || rank > 1 && !anywhere || unicode.IsDigit(first) || typedToo {
					continue
				}
				f, there := out[word]
				if d := far(start, start+len(word)); !there || f.place == i && d < f.far {
					out[word] = foundWord{word, rank, i, d}
				}
			}
		}
		look(to, s[to:], func(a, _ int) int { return a - to })
		look(0, s[:from], func(_, b int) int { return from - b })
	}
	return out
}

// However much is open, no more than so much of it is gone through.
func TestWordsReach(t *testing.T) {
	const line = "nothing that begins with it\n"
	far := text.New("axi_far\n" + strings.Repeat(line, 2*wordReach/len(line)) + "axi_near\n")
	places := []wordPlace{{text: far, from: far.Len(), to: far.Len()}}
	names := func() (out []string) {
		for _, it := range wordsAround(context.Background(), places, "axi", false).items {
			out = append(out, it.Text)
		}
		return out
	}
	if got := names(); !slices.Equal(got, []string{"axi_near"}) {
		t.Errorf("in a large text there are %q", got)
	}
	for range allReach / (2 * wordReach) {
		places = append(places, places[0])
	}
	places = append(places, wordPlace{text: text.New("axi_last")})
	if got := names(); !slices.Equal(got, []string{"axi_near"}) {
		t.Errorf("in many there are %q", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if l := wordsAround(ctx, places, "axi", false); len(l.items) > 0 {
		t.Error("it goes on when nobody waits for it any more")
	}
}

func BenchmarkWordsAround(b *testing.B) {
	r := rand.New(rand.NewPCG(1, 2))
	var sb strings.Builder
	for sb.Len() < 1<<20 {
		fmt.Fprintf(&sb, "  assign %s_%d = %s_q & ~valid_i;\n", []string{"axi", "ready", "data"}[r.IntN(3)], r.IntN(500), []string{"axi", "ready", "data"}[r.IntN(3)])
	}
	x := text.New(sb.String())
	at := x.LineStart(x.Lines() / 2)
	b.SetBytes(int64(x.Len()))
	for b.Loop() {
		wordsAround(context.Background(), []wordPlace{{text: x, from: at, to: at}}, "axi", false)
	}
}

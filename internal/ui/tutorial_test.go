package ui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/tutorial"
)

// typeKeys types keys: characters as they are, and others as <esc> or <C-w>.
func typeKeys(t *testing.T, ed *editor.Editor, keys string) {
	t.Helper()
	for _, m := range regexp.MustCompile(`<[^ >]+>|(?s:.)`).FindAllString(keys, -1) {
		name := m
		if len(m) > 2 {
			name = m[1 : len(m)-1]
		}
		if m == " " {
			name = "space"
		}
		k, err := term.ParseKey(name)
		if err != nil {
			t.Fatal(err)
		}
		ev := term.KeyEvent{Key: k}
		if len(m) == 1 {
			ev.Text = m
		}
		ed.HandleKey(ev)
	}
}

var exercise = regexp.MustCompile("(?s)Change this:\n\n```\n(.*?)```\n\ninto this:\n\n```\n(.*?)```\n")

// Each exercise is done with the keys that its lesson gives, in the order of the text. The
// cursor is at the start of what is to be changed, so the rest is only getting about.
func TestTutorialExercises(t *testing.T) {
	all := tutorial.Text()
	done := []string{
		`8ld12ld`,
		`lae<esc>gh15lithe <esc>`,
		`IThe <esc>jA want<esc>oa cup of tea.<esc>`,
		`wwdgh10lecsneezed<esc>`,
		`jxxd`,
		`xdp`,
		`eyjgheR`,
		`f>d`,
		`3xd`,
		`wwvwwd`,
		`/teh<ret>cthe<esc>ncthe<esc>ncthe<esc>`,
		`CCi- <esc>,`,
		`xsgoat<ret>ctoad<esc>,`,
		`xs\w+<ret><A-)>,`,
		`3x:sort<ret>`,
		`8lmi(cpizza<esc>`,
		`15lems"jgh14lmr"(jgh9lmd(`,
		`5lrajx~jxJjgh5l<C-a>`,
		`A!<esc>j.j.`,
		`Qghf dA has risen.<esc>jQqq`,
	}
	found := exercise.FindAllStringSubmatchIndex(all, -1)
	if len(found) != len(done) || strings.Count(all, "Change this") != len(done) {
		t.Fatalf("there are %d exercises, and keys for %d", len(found), len(done))
	}
	dir := t.TempDir()
	path, err := tutorial.Write(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	options := settings{&themes{}}.options(config.Default().Editor, config.Languages{}, nil)
	for i, m := range found {
		ed := editor.New(noClipboard{}, nil, options)
		ed.Resize(80, 24)
		if err := ed.Open(path); err != nil {
			t.Fatal(err)
		}
		line := strings.Count(all[:m[2]], "\n")
		if i == 10 {
			line-- // the first word is found from before it
		}
		typeKeys(t, ed, "gg")
		for range line {
			typeKeys(t, ed, "j")
		}
		typeKeys(t, ed, done[i])
		want := all[:m[2]] + all[m[4]:m[5]] + all[m[3]:]
		if got := ed.View().Doc().Text().String(); got != want {
			got = strings.TrimPrefix(got, all[:m[2]])
			t.Errorf("%s gives\n%s\nwant\n%s", done[i], got[:min(len(got), m[3]-m[2]+20)], all[m[4]:m[5]])
		}
		if ed.Mode() != editor.Normal || len(ed.View().Selection().Ranges()) != 1 {
			t.Errorf("%s ends in mode %v with %d cursors", done[i], ed.Mode(), len(ed.View().Selection().Ranges()))
		}
	}
}

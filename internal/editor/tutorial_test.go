package editor

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/tutorial"
)

// Every key and command that the tutorial names has to be there.
func TestTutorialKeys(t *testing.T) {
	// What else is written like them: files, what one types, and programs.
	other := []string{"shopping.txt", "shapes.go", "c.t", `\.`, "+", `\w+`, "[+]", "heka", "(", "{", "cd notes", "notes", ".git", "go.mod", "Cargo.toml", "package.json", "roots",
		"project-markers", ".my-project", `[".my-project", ".git"]`, "exclude", `["build", "*.log", "ip/*/docs"]`}
	normal := defaultKeymap()[Normal]
	known := func(s string) bool {
		n := normal
		for _, name := range strings.Fields(strings.TrimLeft(s, "123456789")) { // a number is how often
			if n.command != nil {
				// What such a command asks for, as m i does for a character.
				return slices.Contains([]string{"select_textobject_inside", "select_textobject_around", "surround_add", "surround_replace", "surround_delete", "set_mark", "goto_mark", "select_register"}, n.command.Name)
			}
			name = strings.NewReplacer("ctrl-", "C-", "alt-", "A-").Replace(name)
			k, err := term.ParseKey(name)
			if err != nil {
				return false
			}
			if n = n.next[k]; n == nil {
				return false
			}
		}
		return true
	}
	for _, m := range regexp.MustCompile("`([^`\n]+)`").FindAllStringSubmatch(tutorial.Text(), -1) {
		s := m[1]
		switch {
		case slices.Contains(other, s):
		case strings.HasPrefix(s, "heka "):
		case len(s) > 1 && s[0] == ':':
			name, _, _ := strings.Cut(strings.TrimSuffix(s[1:], "!"), " ")
			if !isTyped(name) && name != "gss" {
				t.Errorf("there is no command %s", s)
			}
		case !known(s):
			t.Errorf("there is no key %s", s)
		}
	}
}

func TestOpenTutorial(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "lessons", "one\n", 0o644)
	e := newTest(t, "#[|]#")
	feed(t, e, ":tutorial<ret>")
	wantError(t, e, "there is no tutorial")
	e.options.Tutorial = func() (string, error) { return "lessons", nil }
	e.ShowStart()
	items, _ := e.Start()
	if !slices.ContainsFunc(items, func(i StartItem) bool { return i.Label == "Tutorial" }) {
		t.Errorf("the menu has %v", items)
	}
	feed(t, e, "T")
	if e.view.doc.Name() != "lessons" {
		t.Errorf("it opens %s", e.view.doc.Name())
	}
}

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func update(t *testing.T, in string) (Updated, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(in), 0o644); err != nil {
		t.Fatal(err)
	}
	u, err := Update(dir, "config.toml")
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return u, string(out)
}

// isIn reports whether all lines of a are in b, in the same order.
func isIn(a, b string) bool {
	rest := strings.Split(b, "\n")
	for line := range strings.SplitSeq(strings.TrimSuffix(a, "\n"), "\n") {
		i := slices.Index(rest, line)
		if i < 0 {
			return false
		}
		rest = rest[i+1:]
	}
	return true
}

func TestUpdate(t *testing.T) {
	for _, in := range []string{
		"",
		"# nothing but this\n",
		"theme = 'nord'",
		"[editor]\nauto-pairs = false\n",
		"# mine\n[editor] # of text\nauto-pairs = false\n# off: key-hints = false\n\n# the shape\n[editor.cursor-shape]\nnormal = 'bar'\n",
		"[editor.statusline]\na = [\n  'mode',\n  'file',\n]\n[editor.rulers]\nshow = true\n",
		"[editor.statusline]\nz = []\n\n[editor]\npersistent-undo = false\n",
		"theme = 'nord'\r\n[editor]\r\nauto-pairs = false\r\n",
		"[editor]\nold-thing = 1\n[old]\nx = 2\n",
		"[editor]\ntodo-words = [\n  [\"TODO\", \"info\"],\n  [\"FIXME\", \"error\"]\n]\nscrolloff = 3\n[editor.git]\ngutter = false\n",
		"theme = \"\"\"\n[editor]\n\"\"\"\n[editor]\nauto-pairs = false\n",
		"[ editor . git ]\ngutter = false\n[\"editor\".'rulers'] # quoted\nshow = true\n",
		string(defaultFile),
	} {
		before, err := values([]byte(in))
		if err != nil {
			t.Fatal(err)
		}
		u, out := update(t, in)
		if !isIn(in, out) {
			t.Errorf("%q\nhas lost something in\n%s", in, out)
		}
		if strings.Contains(in, "\r\n") && strings.Count(out, "\n") != strings.Count(out, "\r\n") {
			t.Errorf("%q has two kinds of line ending", in)
		}
		after, err := values([]byte(out))
		if err != nil || !keeps(after, before) {
			t.Errorf("%q has other values in\n%s", in, out)
		}
		if len(u.NotAdded) > 0 || u.Invalid != nil {
			t.Errorf("%q gives %+v", in, u)
		}
		defaults, _ := values(defaultFile)
		for name, has := range map[string]map[string]any{"": after} {
			var look func(string, map[string]any, map[string]any)
			look = func(path string, want, has map[string]any) {
				for k, v := range want {
					if in, ok := v.(map[string]any); ok {
						sub, _ := has[k].(map[string]any)
						look(path+k+".", in, sub)
					} else if _, ok := has[k]; !ok {
						t.Errorf("%q still has no %s%s", in, path, k)
					}
				}
			}
			look(name, defaults, has)
		}
		// Once is enough.
		if again, same := update(t, out); len(again.Added) > 0 || same != out {
			t.Errorf("%q is changed again by %v", in, again.Added)
		}
	}
}

// go-toml takes a setting in any case, so the default of one that is there must not come after it.
func TestUpdateOtherCase(t *testing.T) {
	for in, added := range map[string]string{
		"Theme = 'nord'\n[Editor]\nAuto-Pairs = false\nscrolloff = 9\n[editor.GIT]\ngutter = false\n":                       "editor.hscrolloff",
		"[Editor.rulers]\nshow = true\n[editor.Rulers]\ncolumns = [7]\n[editor]\nscrolloff = 9\n[Editor]\nhscrolloff = 9\n": "editor.rulers.symbol",
		"[Editor.Git.Aliases]\nGP = 'push -v'\n": "editor.git.aliases.gp", // another one
	} {
		u, out := update(t, in)
		if !sameSettings("config.toml", in, out) {
			t.Errorf("%q does something else after it is\n%s", in, out)
		}
		if !isIn(in, out) || len(u.NotAdded) > 0 || len(u.Unknown) > 0 || !slices.Contains(u.Added, added) {
			t.Errorf("%q gives %+v and\n%s", in, u, out)
		}
		if again, same := update(t, out); len(again.Added) > 0 || same != out {
			t.Errorf("%q is changed again by %v", in, again.Added)
		}
	}
}

func TestUpdateKeepsLineEnds(t *testing.T) {
	for _, in := range []string{"# one\r\n# two\n[editor]\nauto-pairs = false\r\n", "# one\n# two\r\n[editor]\r\nauto-pairs = false"} {
		_, out := update(t, in)
		first, _, _ := strings.Cut(in, "# two")
		for _, line := range []string{in, first + "# two"} {
			if !strings.Contains(out, line) {
				t.Errorf("%q is not in %.200q", line, out)
			}
		}
		if n := strings.Count(out, "\r\n"); (n > 100) != strings.HasPrefix(in, "# one\r") {
			t.Errorf("after %q there are %d of %d lines with \\r\\n", in, n, strings.Count(out, "\n"))
		}
	}
}

func TestUpdateKeepsOrder(t *testing.T) {
	_, out := update(t, "theme = \"nord\"\n\n[editor]\nrestore-position = false\npersistent-undo = true\ntrim-whitespace = true\neditorconfig = true\nauto-reload = true\nsoft-wrap = false\ntext-width = 80\nscrolloff = 5\nhscrolloff = 0\nline-numbers = \"relative\"\ntodo-words = [[\"TODO\", \"info\"], [\"FIXME\", \"error\"], [\"XXX\", \"error\"]]\ntoggle-words = [[\"true\", \"false\"], [\"yes\", \"no\"], [\"on\", \"off\"], [\"posedge\", \"negedge\"], [\"input\", \"output\"], [\"1'b0\", \"1'b1\"]]\nrainbow-brackets = false\nkey-hints = true\nsemantic-highlighting = true\nsearch-highlights = true\nsymbol-highlights = true\nlinked-editing = true\nproject-markers = [\".git\"]\nexclude = []\nfollow-symlinks = false\nexplorer-width = 32\nexplorer-keys = true\nexplorer-icons = \"auto\"\n\n# mine\n[editor.cursor-shape]\nnormal = \"bar\"\nselect = \"bar\"\ninsert = \"bar\"\n")
	want := `theme = "nord"

[editor]
restore-position = false
persistent-undo = true
trim-whitespace = true
editorconfig = true
auto-reload = true
soft-wrap = false
text-width = 80
scrolloff = 5
hscrolloff = 0
line-numbers = "relative"
todo-words = [["TODO", "info"], ["FIXME", "error"], ["XXX", "error"]]
toggle-words = [["true", "false"], ["yes", "no"], ["on", "off"], ["posedge", "negedge"], ["input", "output"], ["1'b0", "1'b1"]]
rainbow-brackets = false
key-hints = true
semantic-highlighting = true
search-highlights = true
symbol-highlights = true
linked-editing = true
project-markers = [".git"]
exclude = []
follow-symlinks = false
explorer-width = 32
explorer-keys = true
explorer-icons = "auto"

# Type the closing bracket or quote along with the opening one.
auto-pairs = true

# Start the line after a comment with its sign, for enter, o and O. Enter on a line with only the
# sign takes it away.
continue-comments = true

# mine
[editor.cursor-shape]
normal = "bar"
select = "bar"
insert = "bar"

# `
	if !strings.HasPrefix(out, want) {
		t.Errorf("got\n%s\nwant it to start with\n%s", out, want)
	}
}

func TestUpdateFinds(t *testing.T) {
	u, _ := update(t, strings.Replace(string(defaultFile), "[editor]\n", "[editor]\nline-number = \"relative\"\n", 1)+"\n[lsp]\nenable = true\n")
	if len(u.Unknown) != 2 || u.Unknown[0].Name != "editor.line-number" || u.Unknown[0].Line != 9 || u.Unknown[1].Name != "lsp" {
		t.Errorf("out of date are %+v", u.Unknown)
	}
	if u.Invalid != nil || len(u.Added) > 0 {
		t.Errorf("there is %+v", u)
	}

	u, _ = update(t, "[editor.cursor-shape]\nnormal = 'round'\n")
	if u.Invalid == nil || !strings.Contains(u.Invalid.Error(), "not a cursor shape") {
		t.Errorf("a wrong value gives %v", u.Invalid)
	}
	u, _ = update(t, "[editor.rulers]\ncolumns = [-1]\n[old]\nx = 1\n")
	if u.Invalid == nil || len(u.Unknown) != 1 {
		t.Errorf("a wrong value beside one out of date gives %+v", u)
	}

	// Nothing can be added to a table in braces.
	in := "[editor]\nrulers = { show = true }\ncursor-shape.normal = 'bar'\n"
	u, out := update(t, in)
	if want := []string{"editor.rulers.columns", "editor.rulers.symbol", "editor.cursor-shape.select", "editor.cursor-shape.insert"}; !sameNames(u.NotAdded, want) {
		t.Errorf("not added are %v, want %v", u.NotAdded, want)
	}
	if !isIn(in, out) || !slices.Contains(u.Added, "editor.statusline.a") {
		t.Errorf("the rest is not added:\n%s", out)
	}
}

// What is wrong is told by the line that it is on now, and not by where it would be once everything
// is added.
func TestCheckLines(t *testing.T) {
	dir := t.TempDir()
	for in, want := range map[string]string{
		"# mine\n[editor]\nauto-pairs = false\nauto-pear = true\n":      "4 editor.auto-pear",
		"[editor]\n[editor.git]\ngutter = false\n[editor.gti]\nx = 1\n": "4 editor.gti",
		"[editor]\nrulers.show = true\nscrolloff = 'far'\n":             "3: ",
		"[editor]\n\nrulers = { show = true, symbl = '|' }\n":           "3 editor.rulers.symbl",
	} {
		path := filepath.Join(dir, "config.toml")
		if err := os.WriteFile(path, []byte(in), 0o644); err != nil {
			t.Fatal(err)
		}
		u, err := Check(dir, "config.toml")
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprint(u.Invalid)
		if len(u.Unknown) == 1 {
			got = fmt.Sprint(u.Unknown[0].Line, " ", u.Unknown[0].Name)
		}
		if !strings.HasPrefix(got, want) || len(u.Added) == 0 {
			t.Errorf("%q gives %q, want %q, and would add %d settings", in, got, want, len(u.Added))
		}
		if data, _ := os.ReadFile(path); string(data) != in {
			t.Errorf("looking at it changed it to %q", data)
		}
	}
}

func sameNames(a, b []string) bool {
	return reflect.DeepEqual(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

func TestUpdateWithoutFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "heka")
	if u, err := Update(dir, "config.toml"); err != nil || !u.Created {
		t.Errorf("there is %+v, %v", u, err)
	}
	if c, err := Load(dir); err != nil || !reflect.DeepEqual(c, Default()) {
		t.Errorf("the file gives %+v, %v", c, err)
	}

	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("theme = \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Update(dir, "config.toml"); err == nil || !strings.Contains(err.Error(), "config.toml:1: ") {
		t.Errorf("a broken file gives %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "theme = \n" {
		t.Errorf("a broken file was changed to %q", data)
	}
}

func TestAliases(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[editor.git.aliases]\nmine = \"log -3\"\ngss = \"\"\ngp = \"push -v\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, when := range []string{"before", "after"} {
		c, err := Load(dir)
		if a := c.Editor.Git.Aliases; err != nil || a["mine"] != "log -3" || a["gss"] != "" || a["gp"] != "push -v" || a["gl"] != "pull" {
			t.Errorf("%s the update there is %v, %v", when, a, err)
		}
		u, err := Update(dir, "config.toml")
		if err != nil || len(u.Unknown) > 0 || u.Invalid != nil || len(u.NotAdded) > 0 {
			t.Errorf("updating gives %+v, %v", u, err)
		}
	}
}

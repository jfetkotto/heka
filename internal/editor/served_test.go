package editor

import (
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/lsp"
)

// serverKeys returns the commands for a server that the hints after space, g, ] and [ have.
func serverKeys(t *testing.T, e *Editor) (out []string) {
	t.Helper()
	e.options.KeyHints = true
	for _, keys := range []string{"<space>", "g", "]", "["} {
		feed(t, e, keys)
		_, hints := e.Hints()
		for name := range serverCommands {
			if slices.ContainsFunc(hints, func(h Hint) bool { return h.Doc == commands[name].Doc }) {
				out = append(out, name)
			}
		}
		feed(t, e, "<esc><esc>")
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// checkListed checks that the palette has all commands for a server, and says what they need.
func checkListed(t *testing.T, e *Editor) {
	t.Helper()
	feed(t, e, "<space>?")
	for name := range serverCommands {
		if !slices.ContainsFunc(e.picker.items, func(s string) bool {
			return strings.HasPrefix(s, name+" ") && strings.HasSuffix(s, commands[name].Doc+needsServer)
		}) {
			t.Errorf("the palette does not list %s as one that needs a server", name)
		}
	}
	feed(t, e, "<esc><esc>")
}

func TestServerCommands(t *testing.T) {
	for name := range serverCommands {
		if commands[name] == nil {
			t.Errorf("there is no command %s", name)
		}
	}

	e := newTest(t, "#[a|]#b\n")
	if got := serverKeys(t, e); len(got) > 0 {
		t.Errorf("without a server there are keys for %v", got)
	}
	checkListed(t, e)
	for _, keys := range []string{"gd", "gr", "gH", "gR", "gC", "]d", "[d", "]D", "[D", "<space>d", "<space>D", "<space>s", "<space>S", "<space>k", "<space>h", "<space>r", "<space>a", "<space>i", "<space>C"} {
		feed(t, e, keys)
		wantError(t, e, "there is no language server for this")
		feed(t, e, "<esc>")
	}

	project(t, "a.go=one\n")
	e = withServers(t, lsp.Server{Name: "none", Command: []string{"no-such-program"}, Languages: []string{"go"}, Optional: true})
	feed(t, e, ":open a.go<ret>")
	if got := serverKeys(t, e); len(got) > 0 {
		t.Errorf("with one that is not installed there are keys for %v", got)
	}
	checkListed(t, e)
	feed(t, e, "]d")
	wantError(t, e, "no-such-program is not installed")

	// Only what the server says that it can do. This one has no implementations.
	e, _ = upkeepTest(t, "ab := 1\n")
	until(t, e, "ready", allReady(e))
	got := serverKeys(t, e)
	for name, method := range serverCommands {
		want := method == "" || e.view.doc.servers[0].client.Provides(method+"Provider")
		if slices.Contains(got, name) != want {
			t.Errorf("with a server, a key for %s: %v, want %v", name, !want, want)
		}
	}
	if !slices.Contains(got, "goto_definition") || slices.Contains(got, "goto_implementation") {
		t.Errorf("with a server there are keys for %v", got)
	}
	checkListed(t, e)
	feed(t, e, "]d")
	wantStatus(t, e, "nothing was found here")
	feed(t, e, ":lsp-stop<ret>")
	if got := serverKeys(t, e); len(got) > 0 {
		t.Errorf("after it was stopped there are keys for %v", got)
	}
}

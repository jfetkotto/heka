package editor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/lsp"
)

// filesHere lists what is on disk, and each file with what is in it.
func filesHere(t *testing.T) string {
	t.Helper()
	var out []string
	if err := filepath.WalkDir(".", func(path string, f os.DirEntry, err error) error {
		switch {
		case err != nil || path == "." || path == "go.mod":
		case f.IsDir():
			out = append(out, path+"/")
		default:
			out = append(out, path+"="+strings.TrimSuffix(onDisk(t, path), "\n"))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, " ")
}

// steps are what a server can want done to files.
type stepsOf struct{ t *testing.T }

func (s stepsOf) create(f string) string {
	return fmt.Sprintf(`{"kind":"create","uri":%q}`, uriOf(s.t, f))
}

func (s stepsOf) rename(from, to string) string {
	return fmt.Sprintf(`{"kind":"rename","oldUri":%q,"newUri":%q}`, uriOf(s.t, from), uriOf(s.t, to))
}

func (s stepsOf) delete(f string) string {
	return fmt.Sprintf(`{"kind":"delete","uri":%q}`, uriOf(s.t, f))
}

// with gives a step options.
func (s stepsOf) with(step, options string) string {
	return strings.TrimSuffix(step, "}") + fmt.Sprintf(`,"options":{%q:true}}`, options)
}

func (s stepsOf) edit(f string, edits ...string) string {
	return fmt.Sprintf(`{"textDocument":{"uri":%q},"edits":[%s]}`, uriOf(s.t, f), strings.Join(edits, ","))
}

// Each step is about the files as those before it leave them, and all is done or nothing.
func TestSteps(t *testing.T) {
	put := func(s string) string { return textEdit(0, 0, 0, s) }
	project(t, "go.mod=", "a.go=a\n")
	e := withServers(t, testServer()) // one for all, each in a directory of its own
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	s := stepsOf{t}
	for i, c := range []struct {
		name, keys string
		steps      func() []string
		want       string // the files after :wa, or what it says if nothing is done
	}{
		{"into a new directory", "", func() []string {
			return []string{s.edit("b.go", put("x")), s.rename("c.go", "e/f/c.go")}
		}, "a.go=a b.go=xb d/ d/x.go=x d/y.go=y e/ e/f/ e/f/c.go=c"},
		{"made in a new directory", "", func() []string {
			return []string{s.create("e/f/n.go"), s.edit("e/f/n.go", put("new\n"))}
		}, "a.go=a b.go=b c.go=c d/ d/x.go=x d/y.go=y e/ e/f/ e/f/n.go=new"},
		{"made without a text", "", func() []string {
			return []string{s.create("e/n.go")}
		}, "a.go=a b.go=b c.go=c d/ d/x.go=x d/y.go=y e/ e/n.go="},
		{"another in the place of one", "", func() []string {
			return []string{s.rename("c.go", "e.go"), s.create("c.go"), s.edit("c.go", put("new\n")), s.edit("e.go", put("x"))}
		}, "a.go=a b.go=b c.go=new d/ d/x.go=x d/y.go=y e.go=xc"},
		{"another in the place of one that is open", ":open c.go<ret>ix<esc>:open a.go<ret>", func() []string {
			return []string{s.rename("c.go", "e.go"), s.create("c.go"), s.edit("c.go", put("new\n"))}
		}, "a.go=a b.go=b c.go=new d/ d/x.go=x d/y.go=y e.go=xc"},
		{"made and moved", "", func() []string {
			return []string{s.create("n.go"), s.edit("n.go", put("new\n")), s.rename("n.go", "e/m.go"), s.edit("e/m.go", put("x"))}
		}, "a.go=a b.go=b c.go=c d/ d/x.go=x d/y.go=y e/ e/m.go=xnew"},
		{"two change places", "", func() []string {
			return []string{s.rename("b.go", "t.go"), s.rename("c.go", "b.go"), s.rename("t.go", "c.go"), s.edit("b.go", put("x"))}
		}, "a.go=a b.go=xc c.go=b d/ d/x.go=x d/y.go=y"},
		{"changed before and after", "", func() []string {
			return []string{s.edit("c.go", put("one ")), s.rename("c.go", "e.go"), s.edit("e.go", textEdit(0, 0, 3, "two"))}
		}, "a.go=a b.go=b d/ d/x.go=x d/y.go=y e.go=two c"},
		{"all of a directory", "", func() []string {
			return []string{s.edit("d/x.go", put("new ")), s.rename("d/x.go", "e/x.go"), s.rename("d/y.go", "e/y.go"), s.delete("d")}
		}, "a.go=a b.go=b c.go=c e/ e/x.go=new x e/y.go=y"},
		{"all of a directory, with a change", ":open d/x.go<ret>i1<esc>:open a.go<ret>", func() []string {
			return []string{s.rename("d/x.go", "e/x.go"), s.rename("d/y.go", "e/y.go"), s.delete("d")}
		}, "a.go=a b.go=b c.go=c e/ e/x.go=1x e/y.go=y"},
		{"a directory", ":open d/x.go<ret>i1<esc>:open a.go<ret>", func() []string {
			return []string{s.rename("d", "e/d"), s.edit("e/d/x.go", put("2")), s.rename("e/d/y.go", "y.go")}
		}, "a.go=a b.go=b c.go=c e/ e/d/ e/d/x.go=21x y.go=y"},
		{"one that is not written yet", ":open n.go<ret>inew<esc>:open a.go<ret>", func() []string {
			return []string{s.rename("n.go", "e/n.go"), s.edit("e/n.go", put("x"))}
		}, "a.go=a b.go=b c.go=c d/ d/x.go=x d/y.go=y e/ e/n.go=xnew"},
		{"only the case of names", ":open c.go<ret>i1<esc>:open a.go<ret>", func() []string {
			return []string{s.rename("c.go", "C.go"), s.edit("C.go", put("2")), s.rename("d", "D"), s.edit("D/x.go", put("3"))}
		}, "C.go=21c D/ D/x.go=3x D/y.go=y a.go=a b.go=b"},
		{"into one that is not written yet", ":open n.go<ret>inew<esc>:open a.go<ret>", func() []string {
			return []string{s.create("n.go"), s.edit("n.go", put("x"))}
		}, "a.go=a b.go=b c.go=c d/ d/x.go=x d/y.go=y n.go=xnew"},

		{"one is left in the directory", "", func() []string {
			return []string{s.edit("b.go", put("x")), s.rename("d/x.go", "e/x.go"), s.delete("d")}
		}, "says: d is a directory that is not empty"},
		{"one is put in the directory", "", func() []string {
			return []string{s.rename("d", "e"), s.create("e/n.go"), s.rename("e/x.go", "x.go"), s.rename("e/y.go", "y.go"), s.delete("e")}
		}, "says: e is a directory that is not empty"},
		{"it is moved already", "", func() []string {
			return []string{s.edit("b.go", put("x")), s.rename("c.go", "e.go"), s.edit("c.go", put("x"))}
		}, "says: there is no file c.go"},
		{"one is there by then", "", func() []string {
			return []string{s.edit("b.go", put("x")), s.rename("c.go", "e.go"), s.rename("b.go", "e.go")}
		}, "says: e.go exists already"},
		{"one is open there", ":open n.go<ret>inew<esc>:open a.go<ret>", func() []string {
			return []string{s.edit("b.go", put("x")), s.rename("c.go", "n.go")}
		}, "says: n.go is open"},
		{"below a file", "", func() []string {
			return []string{s.rename("c.go", "e/c.go"), s.create("b.go/n.go"), s.edit("b.go/n.go", put("x"))}
		}, "says: b.go is not a directory"},
		{"into itself", "", func() []string {
			return []string{s.edit("b.go", put("x")), s.rename("d", "d/e")}
		}, "says: a directory cannot go into itself"},
		{"a change that would be lost", ":open d/x.go<ret>i1<esc>:open a.go<ret>", func() []string {
			return []string{s.rename("d", "e"), s.with(s.delete("e"), "recursive")}
		}, "says: d/x.go has changes that are not written, and would be deleted"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s = stepsOf{t}
			for _, d := range slices.Clone(e.docs) {
				e.close(d)
			}
			dir := filepath.Join(root, fmt.Sprint(i))
			if err := os.MkdirAll(filepath.Join(dir, "d"), 0o755); err != nil {
				t.Fatal(err)
			}
			for name, text := range map[string]string{"a.go": "a\n", "b.go": "b\n", "c.go": "c\n", "d/x.go": "x\n", "d/y.go": "y\n"} {
				writeTestFile(t, filepath.Join(dir, name), text, 0o644)
			}
			t.Chdir(dir)
			feed(t, e, ":open a.go<ret>"+c.keys)
			until(t, e, "ready", allReady(e))
			before := filesHere(t)
			open := len(e.docs)
			answer(e.view.doc.servers[0], "textDocument/prepareRename", rng(0, 0, 1))
			answer(e.view.doc.servers[0], "textDocument/rename", `{"documentChanges":[`+strings.Join(c.steps(), ",")+`]}`)
			asked(t, e, "<space>r")
			asked(t, e, "x<ret>")
			if e.Picker() != nil {
				t.Fatalf("it asks: %s", e.Picker().Title)
			}
			if says, refused := strings.CutPrefix(c.want, "says: "); refused {
				wantStatus(t, e, says)
				if got := filesHere(t); got != before || len(e.docs) != open {
					t.Errorf("a part of it is done: there is\n%s, and %d are open", got, len(e.docs))
				}
				return
			}
			until(t, e, "ready", allReady(e))
			for _, d := range e.docs {
				if len(d.servers) > 0 {
					wantSynced(t, d)
				}
			}
			if msg, isErr := e.Status(); isErr {
				t.Errorf("it says %q", msg)
			}
			feed(t, e, ":wa<ret>")
			if msg, isErr := e.Status(); isErr {
				t.Errorf(":wa says %q", msg)
			}
			if got := filesHere(t); got != c.want {
				t.Errorf("there is\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

// What refers to a file can be changed by the answer to what servers are asked about it, and
// only that: rust-analyzer leaves it out of the rename of a module then.
func TestStepsAreAskedAbout(t *testing.T) {
	const filter = `"registerOptions":{"filters":[{"pattern":{"glob":"**/*.go"}}]}`
	for _, c := range []struct{ name, answer, says, want string }{
		{"with a change", `{"changes":{%q:[` + textEdit(0, 0, 1, "new") + `]}}`, "is now ax: 1 change(s)", "new\n"},
		{"without", `null`, "is now ax: done", "a\n"},
		{"another file moves", `{"documentChanges":[{"kind":"rename","oldUri":%q,"newUri":"file:///nowhere/x.go"}]}`, "the files are changed, but what refers to them may not be: test: ", "a\n"},
		{"it fails", `7`, "the files are changed, but what refers to them may not be: test: ", "a\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := stepsOf{t}
			project(t, "go.mod=", "a.go=a\n", "b.go=b\n", "c.go=c\n", "d/x.go=x\n")
			e := withServers(t, testServer())
			e.Resize(100, 30)
			feed(t, e, ":open a.go<ret>")
			until(t, e, "ready", allReady(e))
			server := e.view.doc.servers[0]
			var all []string
			for _, op := range []string{"willRename", "didRename", "willDelete", "didDelete"} {
				all = append(all, fmt.Sprintf(`{"id":%q,"method":"workspace/%[1]sFiles",%s}`, op, filter))
			}
			serverDoes(server, "ask", "client/registerCapability", `{"registrations":[`+strings.Join(all, ",")+`]}`)
			wantAnswer(t, e, "null")
			answer(server, "textDocument/prepareRename", rng(0, 0, 1))
			answer(server, "textDocument/rename", `{"documentChanges":[`+strings.Join([]string{
				s.rename("b.go", "t.go"), s.rename("t.go", "e/b.go"), s.rename("d/x.go", "x.go"), s.delete("c.go"), s.create("n.go"), s.rename("n.go", "m.go"),
			}, ",")+`]}`)
			if strings.Contains(c.answer, "%") {
				c.answer = fmt.Sprintf(c.answer, uriOf(t, "a.go"))
			}
			answer(server, "workspace/willRenameFiles", c.answer)
			asked(t, e, "<space>r")
			asked(t, e, "x<ret>")
			if p := e.Picker(); p == nil || p.Title != "test wants to delete c.go" {
				t.Fatalf("it does not ask about what is deleted, but has %+v", p)
			}
			feed(t, e, "<down><ret>")
			wantStatus(t, e, c.says)
			wantDoc(t, e, c.want)
			if got, want := filesHere(t), "a.go=a d/ e/ e/b.go=b m.go= x.go=x"; got != want {
				t.Errorf("there is\n%s\nwant\n%s", got, want)
			}
			heard := map[string]json.RawMessage{}
			ask(t, server, "test/asked", nil, &heard)
			moved := fmt.Sprintf(`{"files":[{"newUri":%q,"oldUri":%q},{"newUri":%q,"oldUri":%q}]}`, uriOf(t, "e/b.go"), uriOf(t, "b.go"), uriOf(t, "x.go"), uriOf(t, "d/x.go"))
			gone := fmt.Sprintf(`{"files":[{"uri":%q}]}`, uriOf(t, "c.go"))
			for method, want := range map[string]string{"willRename": moved, "didRename": moved, "willDelete": gone, "didDelete": gone} {
				if method == "willDelete" && strings.HasPrefix(c.says, "the files") {
					want = "" // it failed before that
				}
				if got := string(heard["workspace/"+method+"Files"]); got != want {
					t.Errorf("of %s it hears\n%s\nwant\n%s", method, got, want)
				}
			}
		})
	}
}

// One that takes the place of another is asked about, and what was open of that is closed.
func TestStepsReplace(t *testing.T) {
	s := stepsOf{t}
	project(t, "go.mod=", "a.go=a\n", "b.go=b\n", "c.go=c\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	feed(t, e, ":open b.go<ret>:open c.go<ret>:open a.go<ret>")
	until(t, e, "ready", allReady(e))
	server := e.view.doc.servers[0]
	answer(server, "textDocument/prepareRename", rng(0, 0, 1))
	answer(server, "textDocument/rename", `{"documentChanges":[`+s.with(s.rename("b.go", "c.go"), "overwrite")+`]}`)
	asked(t, e, "<space>r")
	asked(t, e, "x<ret>")
	if p := e.Picker(); p == nil || p.Title != "test wants to delete c.go" {
		t.Fatalf("it does not ask, but has %+v", p)
	}
	feed(t, e, "<down><ret>")
	if got, want := filesHere(t), "a.go=a c.go=b"; got != want {
		t.Errorf("there is %s, want %s", got, want)
	}
	var names []string
	for _, d := range e.docs {
		names = append(names, d.Name())
	}
	if got, open := docText(e, t, "c.go"), strings.Join(names, " "); got != "b\n" || open != "[scratch] c.go a.go" {
		t.Errorf("c.go is %q, and open are %s", got, open)
	}
}

// A file that is made has the line ends that the project asks for.
func TestStepsLineEnds(t *testing.T) {
	s := stepsOf{t}
	project(t, "go.mod=", ".editorconfig=[*.go]\nend_of_line = crlf\n", "a.go=a\r\n")
	e := withServers(t, testServer())
	e.options.EditorConfig = true
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	files, err := lsp.ParseWorkspaceEdit([]byte(`{"documentChanges":[` + s.create("n.go") + "," + s.edit("n.go", textEdit(0, 0, 0, "1\n2\n")) + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	e.applyEdits(e.view.doc.servers[0], nil, files, func(_, _ int, failed error) { err = failed })
	if feed(t, e, ":wa<ret>"); err != nil || onDisk(t, "n.go") != "1\r\n2\r\n" {
		t.Errorf("written is %q (%v)", onDisk(t, "n.go"), err)
	}
}

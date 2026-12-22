package editor

import (
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/syntax"
)

var todoWords = TodoWords{"TODO", "FIXME", "XXX"}

// marked returns the words that stand out in a text, as word:scope.
func marked(d *Document, from, to int) string {
	var out []string
	for _, s := range todoWords.Mark(d, d.Highlights(from, to), from, to) {
		if s.Scope == TodoScope || s.Scope == FixmeScope {
			out = append(out, d.text.Text(s.From, s.To)+":"+strings.TrimPrefix(s.Scope, "comment."))
		}
	}
	return strings.Join(out, " ")
}

func TestTodoWords(t *testing.T) {
	for _, c := range [][3]string{
		{"go", "package a\n\n// TODO: x FIXME\nvar TODO = \"TODO\" // XXX(me)\n", "TODO:todo FIXME:fixme XXX:fixme"},
		{"go", "package a\n\n/* a\nTODO b */\n// TODOS todo xTODO TODO_x éTODO\n", "TODO:todo"},
		{"sv", "module m; // TODO clk\n/* FIXME */ logic TODO = 4'bXXX;\n  initial $display(\"TODO\");\nendmodule\n", "TODO:todo FIXME:fixme"},
		{"py", "# TODO a\nx = 'TODO' # XXX\n", "TODO:todo XXX:fixme"},
		{"c", "int x; // TODO: a\n/* FIXME: b */\n", "TODO:todo FIXME:fixme"},
		{"tcl", "# TODO a\nset x TODO\n", "TODO:todo"},
		{"rust", "/// TODO a\nfn f() {} // XXX\n", "TODO:todo XXX:fixme"},
	} {
		d := newTestIn(t, c[0], "#[|]#"+c[1]).view.doc
		d.structure()
		if got := marked(d, 0, d.text.Len()); got != c[2] {
			t.Errorf("%s: %q has %q, want %q", c[0], c[1], got, c[2])
		}
	}
	// A word that is only partly looked at is still one.
	d := newTestIn(t, "go", "#[|]#package a\n// TODO x\n").view.doc
	d.structure()
	if got := marked(d, 15, 17); got != "DO:todo" {
		t.Errorf("a part of it has %q", got)
	}
	d = newTestIn(t, "go", "#[|]#package a\n// TODOS x\n").view.doc
	d.structure()
	if got := marked(d, 0, 17); got != "" {
		t.Errorf("a part of another word has %q", got)
	}
}

// It shows before the text is parsed anew.
func TestTodoWhileTyping(t *testing.T) {
	e := newTestIn(t, "go", "package a\n\n// a#[\n|]#")
	d := e.view.doc
	d.structure()
	feed(t, e, "i TODO")
	if got := marked(d, 0, d.text.Len()); got != "TODO:todo" {
		t.Errorf("it has %q", got)
	}
}

func TestCommentedLines(t *testing.T) {
	for _, c := range [][3]string{
		{"a.go", "x := 1 // TODO a", "TODO"},
		{"a.go", "x := TODO // FIXME", "FIXME"},
		{"a.go", " * TODO a", "TODO"},
		{"a.go", "x := TODO", ""},
		{"a.py", "x = a # TODO", "TODO"},
		{"a.py", "x = a#TODO", ""},
		{"a.py", "*TODO", ""},
		{"a.sv", "/* XXX", "XXX"},
		{"a.md", "<!-- TODO -->", "TODO"},
		{"a.md", "* TODO", ""},
	} {
		x, _ := todoWords.commented(syntax.Detect(c[0], ""), c[1])
		if x.word != c[2] {
			t.Errorf("%s: %q has %q, want %q", c[0], c[1], x.word, c[2])
		}
	}
}

func TestPickTodo(t *testing.T) {
	project(t, ".git/x=", "b.go=package b\n// TODO: second\n\tx() // FIXME\tthird\nvar TODO = 1\n", "a.sv=// XXX first\n", "run=#!/bin/sh\n# TODO fourth\n", "notes.txt=TODO\n", "c/a.go=// TODOS\n")
	e := openTest(t, "b.go")
	e.options.ProjectMarkers = []string{".git"}
	e.Resize(120, 30)
	feed(t, e, "<space>t")
	wantError(t, e, "there are no words to look for")
	e.options.TodoWords = todoWords
	feed(t, e, "ggOnew<esc>") // what is not written counts, and moves what is below
	if got := detailed(t, e, "<space>t"); got != ": >XXX first|a.sv:1 TODO: second|b.go:3 FIXME third|b.go:4 TODO fourth|run:2" {
		t.Errorf("there is %q", got)
	}
	feed(t, e, "<down><down><ret>")
	wantAt(t, e, "b.go:4:13")
	feed(t, e, "ggOnew<esc><space>'<ret>")
	wantAt(t, e, "b.go:5:13")
	feed(t, e, "<space>'<C-q>")
	if e.quick == nil || len(e.quick.entries) != 4 {
		t.Error("they are not in the quicklist")
	}
	e.options.TodoWords = TodoWords{"NOTHING"}
	feed(t, e, "<space>t")
	loaded(t, e)
	wantStatus(t, e, "nothing is left to do: no comment has NOTHING")
}

// detailed returns the rows of a list with their details.
func detailed(t *testing.T, e *Editor, key string) string {
	t.Helper()
	feed(t, e, key)
	loaded(t, e)
	if e.picker == nil {
		return "no list"
	}
	rows, chosen := e.picker.Rows()
	out := e.picker.prompt.line + ":"
	for i, r := range rows {
		out += map[bool]string{true: " >", false: " "}[i == chosen] + strings.Join(strings.Fields(r.Item), " ") + "|" + r.Detail
	}
	return out
}

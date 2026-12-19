package editor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExpandPath(t *testing.T) {
	t.Setenv("HOME", "/home/a")
	t.Setenv("WORK", "/w")
	t.Setenv("SUB_1", "s$WORK")
	_ = os.Unsetenv("HEKA_NONE")
	for _, c := range [][2]string{
		{"", ""}, {"a/b", "a/b"}, {"~", "/home/a"}, {"~/b", "/home/a/b"}, {"~b", "~b"}, {"a/~/b", "a/~/b"},
		{"$WORK/a", "/w/a"}, {"${WORK}x/$SUB_1", "/wx/s$WORK"}, {"~/$SUB_1", "/home/a/s$WORK"},
		{`a\$WORK`, "a$WORK"}, {"a$", "a$"}, {"$1", "$1"}, {"${WORK", "${WORK"},
	} {
		if got, err := expandPath(c[0]); got != c[1] || err != nil {
			t.Errorf("%q is %q, %v, want %q", c[0], got, err, c[1])
		}
	}
	if got, err := expandPath("$HEKA_NONE/a"); err == nil || err.Error() != "$HEKA_NONE is not set" {
		t.Errorf("a variable that is not set gives %q, %v", got, err)
	}
}

func TestCompletePath(t *testing.T) {
	project(t, "main.go=m", "src/one.go=1", "src/two.go=2", "src/.hid=h", "only/deep/x=x", ".dot=d", "a$b=dollar", "my file=f")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("src", "link"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HEKA_DIR", wd)
	t.Setenv("HEKA_FILE", "main.go")
	t.Setenv("HOME", wd)
	e := newTest(t, "#[x|]#")
	for _, c := range []struct{ keys, line string }{
		{":open ma<tab>", "open main.go"},
		{":o ma<tab>", "o main.go"},
		{":w! ma<tab>", "w! main.go"},
		{":vsplit s<tab>", "vsplit src/"},
		{":sp src/<tab><tab>", "sp src/two.go"},
		{":e src/.<tab>", "e src/.hid"},
		{":e .d<tab>", "e .dot"},
		{":e li<tab><tab>", "e link/one.go"},
		{":e on<tab><tab><tab>", "e only/deep/x"},         // each is all there is
		{":e <tab><tab><tab>/<tab>", "e main.go/"},        // a file has nothing in it
		{":e <S-tab>/<S-tab>", "e src/two.go"},            // the / that was there
		{":e a<tab>", `e a\$b`},                           // is not the variable b
		{":e my<tab>", "e my file"},                       // has no need of quotes
		{":e ~<tab>ma<tab>", "e ~/main.go"},               // stays as typed
		{":e $HEKA_D<tab>ma<tab>", "e $HEKA_DIR/main.go"}, // a directory has a /
		{":e ${heka_f<tab>", "e ${HEKA_FILE}"},
		{":e $HEKA_DIR/src/t<tab>", "e $HEKA_DIR/src/two.go"},
		{":e $HEKA_NONE/<tab>", "e $HEKA_NONE/"},
		{":e none/<tab>", "e none/"},
		{":earlier ma<tab>", "earlier ma"},
	} {
		feed(t, e, c.keys)
		if line, _ := e.prompt.Line(); line != c.line {
			t.Errorf("%s gives %q, want %q", c.keys, line, c.line)
		}
		feed(t, e, "<esc>")
	}

	for _, c := range [][2]string{
		{":open a<tab><ret>", "a$b"},
		{":vsplit $HEKA_DIR/src/one.go<ret>", "src/one.go"},
		{":open ${HEKA_FILE}<ret>", "main.go"},
		{"<space>fa$b", "a$b"}, // one that was not typed is not expanded
	} {
		feed(t, e, c[0])
		if e.picker != nil {
			arrive(t, e)
			feed(t, e, "<C-v>")
		}
		if got := e.view.doc.Name(); got != c[1] {
			t.Errorf("%s opens %s, want %s", c[0], got, c[1])
		}
	}
	feed(t, e, ":open $HEKA_NONE/a<ret>")
	wantError(t, e, "$HEKA_NONE is not set")
	feed(t, e, ":w $HEKA_DIR/new<ret>")
	if _, err := os.Stat(filepath.Join(wd, "new")); err != nil {
		t.Error(err)
	}
}

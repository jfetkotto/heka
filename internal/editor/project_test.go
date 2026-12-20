package editor

import (
	"path/filepath"
	"testing"

	"github.com/jfetkotto/heka/internal/picker"
)

func TestProjectOptions(t *testing.T) {
	project(t, ".top=", "a=it", "ip/.git/x=", "ip/b=no", "ip/docs/c=it", "ip/gen/d=it", "gen/e=it")
	x, err := picker.NewExclude([]string{"gen", "ip/docs"})
	if err != nil {
		t.Fatal(err)
	}
	e := newTest(t, "#[|]#")
	e.options.ProjectMarkers, e.options.Exclude = []string{".top", ".git"}, x
	in, err := filepath.Abs("ip")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(in)
	for _, c := range []struct{ keys, want string }{
		{"<space>f", ">a ip/b"},
		{"<space>F", ">b"}, // where ip/docs is docs
		{"<space>/it", ">ita:1"},
	} {
		feed(t, e, c.keys)
		arrive(t, e)
		if got := rows(e); got != c.want {
			t.Errorf("%s lists %q, want %q", c.keys, got, c.want)
		}
		feed(t, e, "<esc>")
	}
}

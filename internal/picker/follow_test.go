package picker

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/text"
)

func link(t *testing.T, to, path string) {
	t.Helper()
	if err := os.Symlink(to, path); err != nil {
		t.Fatal(err)
	}
}

// Links lead to the same files whether git lists them or not, with rg and without.
func TestFollowLinks(t *testing.T) {
	x, err := NewExclude([]string{"*.log", "left/", "/ip/gen"})
	if err != nil {
		t.Fatal(err)
	}
	both(t, func(t *testing.T) {
		for _, repositories := range [][]string{nil, {"top"}, {"out"}, {"top", "out"}} {
			dir := t.TempDir()
			write(t, dir, "top/a=it", "top/sub/b=it", "out/c=it", "out/d.log=it", "out/gen/e=it", "out/.gitignore=*.o\n", "deep/f=it", "one=it", "gone/g=it")
			top := filepath.Join(dir, "top")
			for _, r := range repositories {
				runGit(t, filepath.Join(dir, r), "init", "-q")
			}
			link(t, "../out", filepath.Join(top, "ip"))
			link(t, "../out", filepath.Join(top, "twice"))
			link(t, "../one", filepath.Join(top, "file"))
			link(t, "../gone", filepath.Join(top, "left"))
			link(t, "nothing", filepath.Join(top, "broken"))
			link(t, "..", filepath.Join(top, "sub", "up"))
			link(t, dir, filepath.Join(top, "above"))
			link(t, "../deep", filepath.Join(dir, "out", "more"))
			link(t, "../top", filepath.Join(dir, "deep", "back"))

			list := func(links bool) (got []string) {
				if err := Files(t.Context(), top, x, "", links, func(f []string) { got = append(got, f...) }); err != nil {
					t.Fatal(err)
				}
				slices.Sort(got)
				return slices.DeleteFunc(got, func(f string) bool { return filepath.Base(f) == ".gitignore" })
			}
			search := func(links bool) (got []string) {
				s := Search{Dir: top, Pattern: "it", Exclude: x, Links: links}
				if err := s.Run(t.Context(), func(h []Hit) {
					for _, h := range h {
						got = append(got, h.Path)
					}
				}); err != nil {
					t.Fatal(err)
				}
				slices.Sort(got)
				return got
			}
			want := []string{"a", "file", "ip/c", "ip/more/f", "sub/b"}
			if got := search(true); !slices.Equal(got, want) {
				t.Errorf("with repositories %q it finds %q, want %q", repositories, got, want)
			}
			if got, want := list(true), slices.Insert(slices.Clone(want), 1, "broken"); !slices.Equal(got, want) {
				t.Errorf("with repositories %q there are %q, want %q", repositories, got, want)
			}
			if got := search(false); !slices.Equal(got, []string{"a", "sub/b"}) {
				t.Errorf("without links it finds %q", got)
			}
			if got := list(false); !slices.Contains(got, "ip") || slices.Contains(got, "ip/c") {
				t.Errorf("without links there are %q", got)
			}
		}
	})
}

// What another repository ignores is left out there too.
func TestFollowIgnored(t *testing.T) {
	both(t, func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "top/a=it", "out/.gitignore=*.o\n", "out/src/b=it", "out/src/b.o=it")
		runGit(t, filepath.Join(dir, "out"), "init", "-q")
		top := filepath.Join(dir, "top")
		link(t, "../out/src", filepath.Join(top, "src"))
		got, err := run(t, Search{Dir: top, Pattern: "it", Links: true})
		if want := []string{"a:0:[it]", "src/b:0:[it]"}; err != nil || !slices.Equal(got, want) {
			t.Errorf("it finds %q, %v, want %q", got, err, want)
		}
		if _, err := run(t, Search{Dir: top, Pattern: "(", Links: true}); err == nil {
			t.Error("no error for a bad regex")
		}
	})
}

// The project can be a link itself, whether others are followed or not.
func TestProjectIsLink(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "real/a=it", "real/b/c=it")
	link(t, "real", filepath.Join(dir, "link"))
	files(t, filepath.Join(dir, "link"), "a", "b/c")
	both(t, func(t *testing.T) {
		for _, links := range []bool{false, true} {
			got, err := run(t, Search{Dir: filepath.Join(dir, "link"), Pattern: "it", Links: links})
			if want := []string{"a:0:[it]", "b/c:0:[it]"}; err != nil || !slices.Equal(got, want) {
				t.Errorf("it finds %q, %v, want %q", got, err, want)
			}
		}
	})
}

// Files that links lead to are found by the name of each link, however many there are.
func TestFollowManyFiles(t *testing.T) {
	x, err := NewExclude([]string{"*.log"})
	if err != nil {
		t.Fatal(err)
	}
	both(t, func(t *testing.T) {
		dir := t.TempDir()
		long := strings.Repeat("d", 200)
		write(t, dir, "top/a=it", "out/.gitignore=*.o\n", "out/x.o=it", "out/.hidden=it", "out/-e b=it", "out/new=it")
		os.Mkdir(filepath.Join(dir, "out", long), 0o755)
		top := filepath.Join(dir, "top")
		want := []string{"a", "again", "hidden", "ignored", "odd", "open"}
		for name, to := range map[string]string{"odd": "-e b", "again": "-e b", "hidden": ".hidden", "ignored": "x.o", "left.log": "x.o", "open": "new"} {
			link(t, filepath.Join("../out", to), filepath.Join(top, name))
		}
		for i := range 1000 {
			name := fmt.Sprintf("f%03d", i)
			write(t, dir, "out/"+long+"/"+name+"=it")
			link(t, filepath.Join("../out", long, name), filepath.Join(top, name))
			want = append(want, name)
		}
		slices.Sort(want)
		var got []string
		s := Search{Dir: top, Pattern: "it", Exclude: x, Links: true, Instead: map[string]text.Rope{"open": text.New("it is")}}
		if err := s.Run(t.Context(), func(h []Hit) {
			for _, h := range h {
				got = append(got, h.Path)
			}
		}); err != nil {
			t.Fatal(err)
		}
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Errorf("it finds %d, want %d: %.300q", len(got), len(want), got)
		}
	})
}

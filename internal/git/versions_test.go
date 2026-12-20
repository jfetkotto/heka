package git

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	repository(t)
	put(t, "a", "1\n2\n")
	put(t, "b", "b\n")
	put(t, "bin", "\x00\n")
	os.Mkdir("dir", 0o755)
	put(t, "dir/é x", "1\n")
	sh(t, "add", ".")
	sh(t, "commit", "-qm", "one")
	sh(t, "tag", "v1")
	sh(t, "switch", "-qc", "topic")
	put(t, "a", "1\n2\n3\n")
	sh(t, "commit", "-qam", "two")
	sh(t, "switch", "-qc", "base", "v1")
	sh(t, "rm", "-q", "b")
	put(t, "new", "n\n")
	sh(t, "add", "new")
	sh(t, "commit", "-qm", "three")
	put(t, "dir/é x", "2\n")
	put(t, "bin", "\x00\x00\n")
	put(t, "v2", "") // a file that is called as a tag is
	sh(t, "tag", "v2")

	for _, c := range []struct{ args, want string }{
		{"", "HEAD now: bin -1-1, dir/é x +1-1"},
		{"v1", "v1 now: b +0-1, bin -1-1, dir/é x +1-1, new +1-0"},
		{"v1 topic", "v1 topic: a +1-0"},
		{"v1..topic", "v1 topic: a +1-0"},
		{"base..topic", "base topic: a +1-0, b +1-0, new +0-1"},
		{"topic..", "topic HEAD: a +0-1, b +0-1, new +1-0"},
		{"v1 -- b dir", "v1 now: b +0-1, dir/é x +1-1"},
		{"v1 dir", "v1 now: dir/é x +1-1"},
		{"dir", "HEAD now: dir/é x +1-1"},
		{"v1 topic -- b", "v1 topic: "},
		{"v1 v2 --", "v1 v2: b +0-1, new +1-0"},
		{"v1 v2", "error: v2 is both a version and a file: write it before -- or after that"},
		{"-- v2", "HEAD now: "},
		{"nothing", "error: there is no file, branch, tag or commit nothing"},
		{"v1 nothing", "error: there is no file, branch, tag or commit nothing"},
		{"v1 a nothing", "error: there is no file nothing: for one that is gone, write it after --"},
		{"v1..nothing", "error: there is no file, branch, tag or commit nothing"},
		{"--output=x", "error: there is no file, branch, tag or commit --output=x"},
		{"v1 topic base", "error: only two versions can be compared"},
	} {
		v, err := Compare(t.Context(), ".", strings.Fields(c.args))
		got := fmt.Sprintf("error: %v", err)
		if err == nil {
			name := v.To.Name
			if v.To.Now() {
				name = "now"
			}
			var files []string
			for _, f := range v.Files {
				files = append(files, fmt.Sprintf("%s %+d-%d", f.Path, f.Added, f.Removed))
			}
			got = strings.ReplaceAll(v.From.Name+" "+name+": "+strings.Join(files, ", "), "-1--1", "-1-1")
		}
		if got != c.want {
			t.Errorf("heka diff %s: %s, want %s", c.args, got, c.want)
		}
	}
	// What topic did since it parted, and not what base did.
	v, err := Compare(t.Context(), ".", []string{"base...topic"})
	if err != nil || len(v.Files) != 1 || v.Files[0].Path != "a" {
		t.Fatalf("base...topic has %v, %v", v, err)
	}
	if from, to, err := v.Texts(t.Context(), v.Files[0]); err != nil || from != "1\n2\n" || to != "1\n2\n3\n" {
		t.Errorf("the texts are %q and %q, %v", from, to, err)
	}
	// From a directory below, and for what is in another repository than that.
	os.Chdir("dir")
	if v, err = Compare(t.Context(), ".", []string{"v1", "--", "é x", "../b"}); err != nil || len(v.Files) != 2 {
		t.Errorf("from below there is %v, %v", v, err)
	}
	if v, err = Compare(t.Context(), "/", []string{"../dir"}); err != nil || !slices.ContainsFunc(v.Files, func(c Changed) bool { return c.Path == "dir/é x" }) {
		t.Errorf("from elsewhere there is %v, %v", v, err)
	}
}

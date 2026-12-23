package git

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Whether other line ends on disk are a change is as git itself sees it.
func TestLoose(t *testing.T) {
	repository(t)
	attrs := []string{"", "-text", "text", "text=auto", "text eol=lf", "text eol=crlf", "text=auto eol=lf", "text=auto eol=crlf"}
	has := []string{"1\n2\n", "1\r\n2\r\n", "1\r\n2\n"}
	attributes, index := "", ""
	var names []string
	for i, attr := range attrs {
		for j, s := range has {
			name := fmt.Sprintf("%d%d", i, j)
			names = append(names, name)
			attributes += name + " " + attr + "\n"
			put(t, "blob", s)
			index += "100644 " + strings.TrimSpace(sh(t, "hash-object", "-w", "--no-filters", "blob")) + "\t" + name + "\n"
		}
	}
	put(t, ".gitattributes", attributes)
	for _, line := range strings.Split(strings.TrimSpace(index), "\n") {
		about, name, _ := strings.Cut(line, "\t")
		sh(t, "update-index", "--add", "--cacheinfo", strings.Replace(about, " ", ",", 1)+","+name)
	}
	repo, loose := read(t, names[0]).Repo, 0
	for _, auto := range []string{"", "false", "input", "true"} {
		if auto != "" {
			sh(t, "config", "core.autocrlf", auto)
		}
		for _, disk := range has {
			for _, name := range names {
				put(t, name, disk)
			}
			changed := strings.Fields(sh(t, "diff", "--name-only"))
			got := make([]bool, len(names))
			var wait sync.WaitGroup
			for some := range slices.Chunk(names, 3) {
				wait.Go(func() {
					for _, name := range some {
						got[slices.Index(names, name)] = repo.Loose(t.Context(), name)
					}
				})
			}
			wait.Wait()
			for i, name := range names {
				if disk == has[i%len(has)] {
					continue
				}
				if want := !slices.Contains(changed, name); got[i] != want {
					t.Errorf("autocrlf=%s, %s, %q in the index and %q on disk: it is %v, want %v", auto, attrs[i/len(has)], has[i%len(has)], disk, got[i], want)
				} else if want {
					loose++
				}
			}
		}
	}
	if loose < 50 {
		t.Errorf("only %d were", loose)
	}
}

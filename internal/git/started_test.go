package git

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStarted(t *testing.T) {
	repository(t)
	put(t, "a", "1\n")
	sh(t, "add", "a")
	dir, _ := os.Getwd()
	t.Setenv("GIT_DIR", filepath.Join(dir, ".git"))
	t.Setenv("GIT_WORK_TREE", dir)
	Started()
	if os.Getenv("GIT_DIR") == "" {
		t.Error("what the user has set is gone")
	}
	for _, name := range []string{"GIT_PREFIX", "GIT_EXTERNAL_DIFF", "GIT_PAGER", "GIT_DIFF_PATH_COUNTER", "GIT_DIFF_PATH_TOTAL"} {
		t.Setenv(name, "")
	}
	copied := filepath.Join(t.TempDir(), "a")
	put(t, copied, "2\n")
	Started()
	if f, err := Read(t.Context(), copied, nil); err == nil {
		t.Errorf("a copy is taken for %s in %s", f.Path, f.Repo.Root)
	}
}

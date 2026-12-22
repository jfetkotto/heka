package git

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMonitor(t *testing.T) {
	const command = "touch ran; false"
	for _, c := range []struct {
		name, scope, value string
		want               []string
	}{
		{"none", "", "", nil},
		{"command of the repository", "--local", command, []string{"-c", "core.fsmonitor=false"}},
		{"git's own", "--local", "true", []string{"-c", "core.fsmonitor=true"}},
		{"of the user", "--global", command, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := repository(t)
			t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "config"))
			if c.scope != "" {
				sh(t, "config", c.scope, "core.fsmonitor", c.value)
			}
			if got := Monitor(t.Context(), dir); !slices.Equal(got, c.want) {
				t.Errorf("it is %q, want %q", got, c.want)
			}
		})
	}
}

// Only to look at a repository must not run what that says.
func TestMonitorDoesNotRun(t *testing.T) {
	repository(t)
	put(t, "a", "1\n")
	sh(t, "add", "a")
	sh(t, "commit", "-q", "-m", "first")
	sh(t, "config", "core.fsmonitor", "touch ran; false")
	put(t, "a", "2\n")
	f := read(t, "a")
	if _, err := f.Repo.Status(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("ran"); err == nil {
		t.Error("it was run")
	}
}

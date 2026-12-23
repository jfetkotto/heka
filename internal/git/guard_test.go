package git

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGuardMonitor(t *testing.T) {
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
			if got := guardOf(t.Context(), dir).args; !slices.Equal(got, c.want) {
				t.Errorf("it is %q, want %q", got, c.want)
			}
		})
	}
}

func trust(t *testing.T, paths ...string) {
	t.Helper()
	if err := Trust(paths); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Trust(nil) })
}

// planted makes a repository that names commands wherever git takes them. Each makes a file
// in the directory that it returns.
func planted(t *testing.T) (ran string) {
	t.Helper()
	dir := repository(t)
	ran = t.TempDir()
	touch := func(name string) string { return "touch '" + filepath.Join(ran, name) + "'; cat" }
	fails := func(name string) string { return "touch '" + filepath.Join(ran, name) + "'; false" }
	put(t, "sub/s", "1\n")
	put(t, "sub/.gitattributes", "* filter=inner\n")
	sh(t, "-C", "sub", "init", "-q")
	sh(t, "-C", "sub", "add", ".")
	sh(t, "-C", "sub", "commit", "-q", "-m", "first")
	put(t, ".gitattributes", "f filter=evil\nt diff=evil\n")
	for _, name := range []string{"f", "t", "plain"} {
		put(t, name, "1\n")
	}
	sh(t, "-c", "advice.addEmbeddedRepo=false", "add", ".")
	sh(t, "commit", "-q", "-m", "first")
	put(t, "missing", "gone\n")
	sh(t, "add", "missing")
	sh(t, "commit", "-q", "-m", "missing")
	id := strings.TrimSpace(sh(t, "rev-parse", "HEAD:missing"))
	if err := os.Remove(filepath.Join(".git/objects", id[:2], id[2:])); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][3]string{
		{".", "core.fsmonitor", fails("monitor")},
		{".", "filter.evil.clean", touch("clean")}, {".", "filter.evil.smudge", touch("smudge")}, {".", "filter.evil.required", "true"},
		{".", "diff.evil.textconv", touch("textconv") + " <"}, {".", "diff.evil.command", touch("command")}, {".", "diff.external", touch("external")},
		{"sub", "core.fsmonitor", fails("inner-monitor")}, {"sub", "filter.inner.clean", touch("inner-clean")},
		{".", "submodule.sub.ignore", "none"}, {".", "submodule.recurse", "true"},
		{".", "core.repositoryformatversion", "1"}, {".", "extensions.partialClone", "origin"}, {".", "remote.origin.promisor", "true"},
		{".", "remote.origin.url", dir}, {".", "remote.origin.uploadpack", fails("uploadpack")},
	} {
		sh(t, "-C", c[0], "config", c[1], c[2])
	}
	for _, name := range []string{"f", "t", "plain", "missing", "sub/s"} {
		put(t, name, "2\n")
	}
	return ran
}

// look does all that only looks at a repository. Some of it can fail.
func look(t *testing.T) {
	ctx := t.Context()
	repo, _, err := Find(ctx, ".")
	if err != nil {
		t.Fatal(err)
	}
	files, err := repo.Status(ctx)
	if err != nil {
		t.Error(err)
	}
	for _, f := range files {
		_ = f.Load(ctx)
	}
	for _, name := range []string{"f", "t", "plain", "missing"} {
		_, _ = Read(ctx, name, nil)
		_, _ = repo.BlameText(ctx, name, 0, "2\n")
		_, _ = repo.BlameCommit(ctx, "HEAD", name, 0)
	}
	_, _ = repo.Summary(ctx)
	_, _ = repo.Draft(ctx)
	_, _ = Compare(ctx, ".", nil)
	for _, args := range [][]string{{"ls-files", "-z", "--cached", "--recurse-submodules"}, {"ls-files", "-z", "--others", "--exclude-standard"}} {
		if out, err := Looking(ctx, ".", args...).CombinedOutput(); err != nil {
			t.Errorf("%v: %s", err, out)
		}
	}
}

func ranIn(t *testing.T, dir string) (names []string) {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		names = append(names, f.Name())
	}
	return names
}

// Only to look at a repository must not run what that says.
func TestLookingDoesNotRun(t *testing.T) {
	ran := planted(t)
	look(t)
	if names := ranIn(t, ran); len(names) > 0 {
		t.Errorf("it has run %q", names)
	}
	// Nor is anything put in the index as it is without the filter.
	f := read(t, "f")
	for name, stage := range map[string]func() error{
		"text":  func() error { return f.Stage(t.Context(), "2\n") },
		"file":  func() error { return f.Add(t.Context()) },
		"files": func() error { return f.Repo.StageAll(t.Context(), []*File{read(t, "plain"), f}) },
	} {
		if err := stage(); err == nil || !strings.Contains(err.Error(), "trusted-repositories") {
			t.Errorf("staging the %s gives %v", name, err)
		}
	}
	if f.Refused == nil || read(t, "plain").Refused != nil {
		t.Error("it is not known which file needs the filter")
	}
	if out := sh(t, "-c", "core.fsmonitor=false", "diff", "--cached", "--raw", "--no-ext-diff"); out != "" {
		t.Errorf("there is staged\n%s", out)
	}
	if err := read(t, "plain").Add(t.Context()); err != nil {
		t.Error(err)
	}
	if names := ranIn(t, ran); len(names) > 0 {
		t.Errorf("staging has run %q", names)
	}
}

func TestTrusted(t *testing.T) {
	ran := planted(t)
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	trust(t, dir)
	look(t)
	if names := ranIn(t, ran); !slices.Contains(names, "clean") || !slices.Contains(names, "monitor") {
		t.Errorf("it has only run %q", names)
	}
	f := read(t, "f")
	if err := f.Add(t.Context()); err != nil || f.Refused != nil {
		t.Errorf("it is not staged: %v, %v", err, f.Refused)
	}

	if err := Trust([]string{"work"}); err == nil {
		t.Error("a relative path is taken")
	}
	for path, want := range map[string]bool{dir: true, filepath.Join(dir, "sub"): true, dir + "2": false, "/": false} {
		if got := isTrusted(path); got != want {
			t.Errorf("%s is trusted: %v", path, got)
		}
	}
}

// What the user has for all repositories runs, also where the repository says the same.
func TestFilterOfUser(t *testing.T) {
	for name, own := range map[string]string{"not there": "", "the same": "tr a-z A-Z", "another": "touch ran; cat"} {
		t.Run(name, func(t *testing.T) {
			repository(t)
			t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "config"))
			sh(t, "config", "--global", "filter.up.clean", "tr a-z A-Z")
			if own != "" {
				sh(t, "config", "filter.up.clean", own)
			}
			put(t, ".gitattributes", "* filter=up\n")
			put(t, "a", "x\n")
			f := read(t, "a")
			err := f.Add(t.Context())
			if name == "another" {
				if err == nil {
					t.Error("it is staged with a filter that is not the one of the repository")
				}
			} else if err != nil {
				t.Error(err)
			} else if out := sh(t, "cat-file", "blob", ":a"); out != "X\n" {
				t.Errorf("there is %q staged", out)
			}
			if _, err := os.Stat("ran"); err == nil {
				t.Error("it was run")
			}
		})
	}
}

// Such a name cannot be given to git with another value.
func TestFilterWithOddName(t *testing.T) {
	repository(t)
	put(t, ".gitattributes", "* filter=a=b\n")
	put(t, "a", "1\n")
	sh(t, "add", ".")
	sh(t, "commit", "-q", "-m", "first")
	sh(t, "config", "filter.a=b.clean", "touch ran; cat")
	put(t, "a", "2\n")
	if _, _, err := Find(t.Context(), "."); err == nil || !strings.Contains(err.Error(), "trusted-repositories") {
		t.Errorf("the error is %v", err)
	}
	if _, err := os.Stat("ran"); err == nil {
		t.Error("it was run")
	}
}

// Each of the two ways to keep git from getting what is missing is enough, as an older one
// only knows the second.
func TestNoFetch(t *testing.T) {
	ran := planted(t)
	id := strings.TrimSpace(sh(t, "-c", "core.fsmonitor=false", "rev-parse", "HEAD:missing"))
	for _, c := range []struct {
		url     string
		without []string // of what the guard sets
		runs    bool
	}{
		{"", noFetch, true}, // or this shows nothing
		{"", noFetch[:1], false},
		{"", noFetch[1:], false},
		{"ext::touch " + filepath.Join(ran, "uploadpack"), noFetch, true},
		{"ext::touch " + filepath.Join(ran, "uploadpack"), noFetch[:1], false},
	} {
		if c.url != "" {
			sh(t, "config", "remote.origin.url", c.url)
			sh(t, "config", "protocol.ext.allow", "always")
		}
		cmd := Looking(t.Context(), ".", "cat-file", "-p", id)
		cmd.Env = slices.DeleteFunc(cmd.Env, func(s string) bool { return slices.Contains(c.without, s) })
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Errorf("without %q what is missing is there: %s", c.without, out)
		}
		if names := ranIn(t, ran); slices.Contains(names, "uploadpack") != c.runs {
			t.Errorf("without %q it has run %q from %q", c.without, names, c.url)
		}
		os.Remove(filepath.Join(ran, "uploadpack"))
	}
}

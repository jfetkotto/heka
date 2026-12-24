package git

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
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
			if got, ok := strings.CutPrefix(strings.Join(guardOf(t.Context(), dir).args, " "), strings.Join(always, " ")); !ok || strings.TrimSpace(got) != strings.Join(c.want, " ") {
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
	// Something is staged for the submodule, which has yet more that is not.
	put(t, "sub/s", "2\n")
	sh(t, "-C", "sub", "commit", "-q", "-a", "-m", "second")
	sh(t, "add", "sub")
	for _, c := range [][3]string{
		{".", "core.fsmonitor", fails("monitor")},
		{".", "diff.submodule", "diff"}, {"sub", "diff.external", touch("inner-external")},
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
		put(t, name, "3\n")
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
		_, _ = repo.BlameText(ctx, name, 0, "3\n")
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
		"text":  func() error { return f.Stage(t.Context(), "3\n") },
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
	if out := sh(t, "-c", "core.fsmonitor=false", "diff", "--cached", "--raw", "--no-ext-diff", "--ignore-submodules"); out != "" {
		t.Errorf("there is staged\n%s", out)
	}
	if err := read(t, "plain").Add(t.Context()); err != nil {
		t.Error(err)
	}
	if names := ranIn(t, ran); len(names) > 0 {
		t.Errorf("staging has run %q", names)
	}
}

// What git has of a file with a filter that does not run is not what the file has, and is not
// to be taken for that anywhere.
func TestNoTextWithoutFilter(t *testing.T) {
	merging(t, map[string][3]string{"secret": {"1\n", "2\n", "3\n"}})
	put(t, ".gitattributes", "secret filter=enc\n")
	sh(t, "config", "filter.enc.smudge", "tr 123 abc")
	ctx := t.Context()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	f := read(t, "secret")
	if f.Refused == nil || f.Head.Text != "" {
		t.Errorf("the last commit has %q (%v)", f.Head.Text, f.Refused)
	}
	for name, get := range map[string]func(f *File) (string, error){
		"the last commit": func(f *File) (string, error) { return f.HeadData(ctx) },
		"a side": func(f *File) (string, error) {
			s, err := f.Sides(ctx)
			return s.Ours.Text, err
		},
		"a version": func(f *File) (string, error) {
			v, err := Compare(ctx, dir, []string{"HEAD~1", "HEAD"})
			if err != nil || len(v.Files) != 1 {
				t.Fatal(v, err)
			}
			_, to, err := v.Data(ctx, v.Files[0])
			return to, err
		},
		"the history": func(f *File) (string, error) {
			h, err := f.History(ctx)
			if err != nil {
				t.Fatal(err)
			}
			text, _, err := h.Text(ctx, "HEAD")
			return text, err
		},
		"blame": func(f *File) (string, error) {
			b, err := f.Repo.BlameText(ctx, "secret", 0, "b\n")
			if err != nil {
				return "", err
			}
			return b.Text, nil
		},
		"blame of a commit": func(f *File) (string, error) {
			b, err := f.Repo.BlameCommit(ctx, "HEAD", "secret", 0)
			if err != nil {
				return "", err
			}
			return b.Text, nil
		},
	} {
		if got, err := get(f); err == nil || !strings.Contains(err.Error(), "trusted-repositories") || got != "" {
			t.Errorf("%s gives %q, %v", name, got, err)
		}
		trust(t, dir)
		if got, err := get(f); err != nil || got != "b\n" {
			t.Errorf("%s gives %q, %v once it is trusted", name, got, err)
		}
		trust(t)
	}
	trust(t, dir)
	if f, err = Read(ctx, "secret", f); err != nil || f.Head.Text != "b\n" {
		t.Errorf("once it is trusted the last commit has %q (%v)", f.Head.Text, err)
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
	if names := ranIn(t, ran); !slices.Contains(names, "clean") || !slices.Contains(names, "monitor") || !slices.Contains(names, "inner-external") {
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

// The settings can include a file that the repository has, and another commit or branch has other
// settings in it, or includes them at all.
func TestSettingsThatChange(t *testing.T) {
	dir := repository(t)
	ran := filepath.Join(t.TempDir(), "ran")
	const harmless = "[alias]\n\tst = status\n"
	evil := "[core]\n\tfsmonitor = \"touch '" + ran + "'; false\"\n"
	put(t, "shared", harmless)
	put(t, "other", evil)
	put(t, "a", "1\n")
	sh(t, "add", ".")
	sh(t, "commit", "-q", "-m", "first")
	sh(t, "config", "include.path", "../shared")
	sh(t, "config", "includeIf.onbranch:side.path", "../other")
	r := &Repo{Root: dir}
	look := func(when string) {
		t.Helper()
		if _, err := r.Summary(t.Context()); err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(ran); err == nil {
			t.Errorf("%s what the repository names is run", when)
		}
	}
	look("at first")
	put(t, "shared", evil)
	look("after a change")
	put(t, "shared", harmless)
	if err := os.WriteFile(".git/HEAD", []byte("ref: refs/heads/side\n"), 0o644); err != nil { // no git runs for this
		t.Fatal(err)
	}
	look("on another branch")

	sh(t, "status") // which does run it, or this shows nothing
	if _, err := os.Stat(ran); err != nil {
		t.Errorf("git does not run it either: %v", err)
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

// hook puts one in a git directory, that makes a file.
func hook(t *testing.T, dir, name, makes string) {
	t.Helper()
	put(t, dir+"/hooks/"+name, "#!/bin/sh\ntouch '"+makes+"'\n")
	if err := os.Chmod(dir+"/hooks/"+name, 0o755); err != nil {
		t.Fatal(err)
	}
}

// touched gives a file another time than the index has for it, as after unpacking an archive.
// git writes the index again when it finds that nothing else is new.
func touched(t *testing.T, name string) {
	t.Helper()
	if err := os.Chtimes(name, time.Time{}, time.Unix(1e9, 0)); err != nil {
		t.Fatal(err)
	}
}

// Hooks run while git only looks, but not those of a repository that is not trusted.
func TestLookingRunsNoHook(t *testing.T) {
	for _, trusted := range []bool{false, true} {
		dir := repository(t)
		ran := t.TempDir()
		for _, name := range []string{"a", "same", "missing"} {
			put(t, name, name+"\n")
		}
		sh(t, "add", ".")
		sh(t, "commit", "-q", "-m", "first")
		// It has all but one object, which is to be had from another that works.
		sh(t, "clone", "-q", "--bare", ".", "full")
		for _, c := range [][2]string{{"uploadpack.allowFilter", "true"}, {"uploadpack.allowAnySHA1InWant", "true"}} {
			sh(t, "-C", "full", "config", c[0], c[1])
		}
		id := strings.TrimSpace(sh(t, "rev-parse", "HEAD:missing"))
		if err := os.Remove(filepath.Join(".git/objects", id[:2], id[2:])); err != nil {
			t.Fatal(err)
		}
		for _, c := range [][2]string{
			{"core.repositoryformatversion", "1"}, {"extensions.partialClone", "origin"}, {"remote.origin.promisor", "true"}, {"remote.origin.url", "full"},
			// Git before 2.54 does not know of these.
			{"hook.named.event", "post-index-change"}, {"hook.named.command", "touch '" + filepath.Join(ran, "named") + "'"},
		} {
			sh(t, "config", c[0], c[1])
		}
		for _, name := range []string{"post-index-change", "reference-transaction", "post-checkout"} {
			hook(t, ".git", name, filepath.Join(ran, name))
		}
		put(t, "a", "changed\n")
		touched(t, "same")
		if trusted {
			trust(t, dir)
		}
		r, _, err := Find(t.Context(), ".")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Summary(t.Context()); err != nil {
			t.Error(err)
		}
		if f := read(t, "missing"); f.Head.Text != "missing\n" {
			t.Errorf("what was missing is %q", f.Head.Text)
		}
		if err := read(t, "a").Add(t.Context()); err != nil {
			t.Error(err)
		}
		names := ranIn(t, ran)
		if !trusted && len(names) > 0 {
			t.Errorf("it has run %q", names)
		}
		// Git 2.43 does not run the one for references then, as 2.54 does.
		if trusted && !slices.Contains(names, "post-index-change") {
			t.Errorf("where the repository is trusted it has only run %q", names)
		}
	}
}

// It cannot be turned off under such a name.
func TestHookWithOddName(t *testing.T) {
	repository(t)
	sh(t, "config", "hook.a=b.event", "post-index-change")
	sh(t, "config", "hook.a=b.command", "touch ran")
	if _, _, err := Find(t.Context(), "."); err == nil || !strings.Contains(err.Error(), "trusted-repositories") {
		t.Errorf("the error is %v", err)
	}
}

// All that names a program for getting what is missing keeps git from doing so, unless the user
// has the same for all repositories. git-lfs is then not run either: it reads the same.
func TestGuardFetch(t *testing.T) {
	users, own := func(s string) setting { return setting{value: s} }, func(s string) setting { return setting{value: s, own: true} }
	for _, c := range []struct {
		name  string
		all   []setting // without the key
		fetch bool
	}{
		{"the user's", []setting{users("a")}, true},
		{"the repository's", []setting{own("a")}, false},
		{"both, and they differ", []setting{users("a"), own("b")}, false},
		{"both the same", []setting{users("a"), own("a")}, true},
		{"one of the user's", []setting{users("a"), users("b"), own("a")}, true},
		{"another before that of the user", []setting{users("a"), own("b"), own("a")}, false},
	} {
		for _, key := range []string{"core.sshcommand", "core.gitproxy", "core.askpass", "core.alternaterefscommand", "credential.helper", "credential.https://x.y.helper",
			"remote.origin.uploadpack", "remote.origin.vcs", "protocol.ext.allow", "gc.recentobjectshook",
			"lfs.extension.x.smudge", "lfs.customtransfer.x.path", "lfs.standalonetransferagent", "lfs.https://x.y.standalonetransferagent"} {
			for i := range c.all {
				c.all[i].key = key
			}
			g := guardAgainst(c.all)
			if fetch := len(g.env) == 0; fetch != c.fetch || g.blocked["lfs"] == c.fetch || slices.Contains(g.args, "filter.lfs.process=") == c.fetch {
				t.Errorf("%s of %s: git gets what is missing: %v, and lfs is blocked: %v, with %q", key, c.name, fetch, g.blocked["lfs"], g.args)
			}
		}
	}
	// git has to give all of them, for this to be of use.
	repository(t)
	keys := []string{"core.askPass", "core.alternateRefsCommand", "gc.recentObjectsHook", "hook.x.command", "lfs.extension.x.clean", "lfs.standaloneTransferAgent", "lfs.https://x.y.standaloneTransferAgent"}
	for _, key := range keys {
		sh(t, "config", key, "x")
	}
	sh(t, "config", "lfs.url", "https://x.y")
	all, err := settings(t.Context(), ".")
	if err != nil || len(all) != len(keys)+1 { // and the version
		t.Errorf("there are %+v, %v", all, err)
	}
}

// A clone can bring a directory that is laid out as a repository, with settings and hooks.
// That is not one to look at.
func TestNestedRepository(t *testing.T) {
	repository(t)
	ran := t.TempDir()
	put(t, "docs/tree/guide", "1\n")
	put(t, "docs/tree/same", "1\n")
	sh(t, "init", "-q", "--bare", "inner")
	files, err := os.ReadDir("inner")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.Rename("inner/"+f.Name(), "docs/"+f.Name()); err != nil {
			t.Fatal(err)
		}
	}
	inner := func(args ...string) { sh(t, append([]string{"--git-dir=docs", "--work-tree=docs/tree"}, args...)...) }
	inner("config", "core.bare", "false")
	inner("config", "core.worktree", "tree")
	inner("add", ".")
	inner("commit", "-q", "-m", "inner")
	hook(t, "docs", "post-index-change", filepath.Join(ran, "hook"))
	put(t, "docs/tree/guide", "2\n")
	touched(t, "docs/tree/same")
	if r, _, err := Find(t.Context(), "docs/tree"); err == nil {
		t.Errorf("it is taken for a repository, %+v", r)
		_, _ = r.Summary(t.Context())
	} else if !errors.Is(err, ErrNone) {
		t.Errorf("the error is %v", err)
	}
	if names := ranIn(t, ran); len(names) > 0 {
		t.Errorf("it has run %q", names)
	}
}

// What is said of a commit is one line, and to say it runs nothing that a repository names.
func TestCommitWithSignatures(t *testing.T) {
	dir := repository(t)
	ran := t.TempDir()
	put(t, "gpg", "#!/bin/sh\ntouch '"+filepath.Join(ran, "gpg")+"'\n")
	if err := os.Chmod("gpg", 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, "a", "1\n")
	sh(t, "add", "a")
	sh(t, "commit", "-q", "-m", "first")
	// Another commit, that says it is signed.
	raw := strings.Replace(sh(t, "cat-file", "commit", "HEAD"), "\n\n", "\ngpgsig -----BEGIN PGP SIGNATURE-----\n x\n -----END PGP SIGNATURE-----\n\n", 1)
	put(t, "raw", raw)
	id := strings.TrimSpace(sh(t, "hash-object", "-t", "commit", "-w", "raw"))
	sh(t, "update-ref", "HEAD", id)
	sh(t, "config", "log.showSignature", "true")
	sh(t, "config", "gpg.program", filepath.Join(dir, "gpg"))
	repo, _, err := Find(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if out := sh(t, "log", "-1"); len(ranIn(t, ran)) == 0 {
		t.Fatalf("this shows nothing, as git does not ask gpg: %s", out)
	}
	os.Remove(filepath.Join(ran, "gpg"))
	if short, err := repo.last(t.Context()); err != nil || strings.Contains(short, "\n") || !strings.HasSuffix(short, " first") {
		t.Errorf("the commit is %q, %v", short, err)
	}
	if names := ranIn(t, ran); len(names) > 0 {
		t.Errorf("it has run %q", names)
	}
}

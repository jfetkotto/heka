package git

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A git that takes too long is stopped. It has to get the chance to remove its lock, and
// what it started is to end too.
func TestStoppedTidiesUp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AT", dir)
	standIn(t, `case "$*" in *config*) exit 1;; esac
trap 'rm -f "$AT/index.lock"; exit 1' TERM
sleep 60 &
echo $! > "$AT/child"
touch "$AT/index.lock"
wait`)
	lock := filepath.Join(dir, "index.lock")
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() {
		_, err := run(ctx, dir, "", "add", "x")
		done <- err
	}()
	wait(t, "the lock", func() bool { _, err := os.Stat(lock); return err == nil })
	stop()
	select {
	case err := <-done:
		if err == nil {
			t.Error("no error, though it was stopped")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("it goes on")
	}
	if _, err := os.Stat(lock); err == nil {
		t.Error("the lock is still there")
	}
	said, err := os.ReadFile(filepath.Join(dir, "child"))
	if err != nil {
		t.Fatal(err)
	}
	child, err := strconv.Atoi(strings.TrimSpace(string(said)))
	if err != nil {
		t.Fatal(err)
	}
	wait(t, "the end of what it started", func() bool { return syscall.Kill(child, 0) != nil })
}

// What git leaves behind can hold on to its output. That git is done all the same.
func TestLeftBehind(t *testing.T) {
	standIn(t, `case "$*" in *config*) exit 1;; esac
sleep 8 &
echo done`)
	t.Run("own", func(t *testing.T) {
		t.Parallel()
		out, err := run(context.Background(), ".", "", "status")
		if err != nil || out != "done\n" {
			t.Errorf("%q, %v", out, err)
		}
	})
	t.Run("typed", func(t *testing.T) {
		t.Parallel()
		out, err := Command(context.Background(), ".", 80, "push")
		if err != nil || out != "done\n" {
			t.Errorf("%q, %v", out, err)
		}
	})
	t.Run("commit", func(t *testing.T) {
		t.Parallel()
		out, err := (&Repo{Root: "."}).Commit(context.Background(), "x")
		if err != nil || out != "done" {
			t.Errorf("%q, %v", out, err)
		}
	})
}

func wait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("waited in vain for %s", what)
		}
	}
}

package term

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func script(s string) []string { return []string{"sh", "-c", s} }

// What a tool leaves behind can hold on to its output for as long as it likes.
func TestClipboardLeftBehind(t *testing.T) {
	file := t.TempDir() + "/clip"
	cb := &Clipboard{copy: script("cat > " + file + "; sleep 5 &"), paste: script("cat " + file + "; sleep 5 &")}
	for _, s := range []string{"some", ""} {
		start := time.Now()
		if err := cb.Copy(s); err != nil {
			t.Errorf("copying %q: %v", s, err)
		}
		if data, err := os.ReadFile(file); err != nil || string(data) != s {
			t.Errorf("%q was copied as %q, %v", s, data, err)
		}
		if got, err := cb.Paste(); err != nil || got != s {
			t.Errorf("%q is pasted as %q, %v", s, got, err)
		}
		if took := time.Since(start); took > 4*time.Second {
			t.Errorf("%q took %v", s, took)
		}
	}
}

func TestClipboardHangs(t *testing.T) {
	cb := &Clipboard{copy: script("sleep 9; :"), paste: script("sleep 9; :")}
	start := time.Now()
	errs := make(chan error, 2)
	go func() { errs <- cb.Copy("") }()
	go func() { _, err := cb.Paste(); errs <- err }()
	for range 2 {
		if err := <-errs; !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("the error is %v", err)
		}
	}
	if took := time.Since(start); took > 6*time.Second {
		t.Errorf("it took %v", took)
	}
}

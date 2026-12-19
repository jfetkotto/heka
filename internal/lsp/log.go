package lsp

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Log has what servers say and what happened to them. It is for any goroutine
// to write to, and keeps only the last lines: servers can say a lot.
type Log struct {
	mu    sync.Mutex
	lines []string
}

const maxLog = 2000

// Add adds what there is to say about a server.
func (l *Log) Add(server, format string, args ...any) {
	now := time.Now().Format("15:04:05")
	s := strings.TrimRight(fmt.Sprintf(format, args...), "\r\n")
	l.mu.Lock()
	defer l.mu.Unlock()
	for line := range strings.SplitSeq(s, "\n") {
		l.lines = append(l.lines, now+" "+server+": "+strings.ToValidUTF8(line, "\uFFFD"))
	}
	if len(l.lines) > 2*maxLog {
		l.lines = append([]string(nil), l.lines[len(l.lines)-maxLog:]...)
	}
}

func (l *Log) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.lines) == 0 {
		return ""
	}
	return strings.Join(l.lines, "\n") + "\n"
}

// lineWriter logs what a server writes to its standard error, by line.
type lineWriter struct {
	log    *Log
	server string
	rest   []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	const tooLong = 10_000
	w.rest = append(w.rest, p...)
	i := bytes.LastIndexByte(w.rest, '\n')
	if i < 0 && len(w.rest) > tooLong {
		i = len(w.rest) - 1
	}
	if i >= 0 {
		w.log.Add(w.server, "%s", w.rest[:i+1])
		w.rest = append(w.rest[:0], w.rest[i+1:]...)
	}
	return len(p), nil
}

func (w *lineWriter) flush() {
	if len(w.rest) > 0 {
		w.log.Add(w.server, "%s", w.rest)
		w.rest = nil
	}
}

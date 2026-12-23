// Package worker starts goroutines that do not take the editor down with them. A panic ends
// the process wherever it is, but only on the goroutine that has the terminal are there
// deferred calls that keep changes which are not written, and give the terminal back.
package worker

import (
	"fmt"
	"runtime/debug"
	"sync/atomic"
)

// Panic is what a goroutine has ended with.
type Panic struct {
	Value any
	Stack []byte // of that goroutine
}

func (p *Panic) Error() string { return fmt.Sprintf("%v\n\non a worker:\n%s", p.Value, p.Stack) }

var handler atomic.Pointer[func(*Panic)]

// Handle has f called with each panic, on the goroutine that it is of, until stop is called.
// Without it they end the process, as they do in tests.
func Handle(f func(*Panic)) (stop func()) {
	handler.Store(&f)
	return func() { handler.CompareAndSwap(&f, nil) }
}

// Go runs f on a goroutine of its own.
func Go(f func()) { go Do(f) }

// Do runs f, and returns even if that panics.
func Do(f func()) {
	defer Catch()
	f()
}

// Catch is to be deferred by goroutines that something else has started.
func Catch() {
	v := recover()
	if v == nil {
		return
	}
	f := handler.Load()
	if f == nil {
		panic(v)
	}
	(*f)(&Panic{v, debug.Stack()})
}

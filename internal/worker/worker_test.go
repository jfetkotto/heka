package worker

import (
	"strings"
	"testing"
)

func TestPanic(t *testing.T) {
	got := make(chan *Panic, 1)
	stop := Handle(func(p *Panic) { got <- p })
	Go(func() { panic("oh no") })
	if p := <-got; p.Value != "oh no" || !strings.Contains(p.Error(), "worker_test.go") {
		t.Errorf("it is handed %v", p)
	}
	stop()

	defer func() {
		if v := recover(); v != "oh no" {
			t.Errorf("without a handler there is %v", v)
		}
	}()
	Do(func() { panic("oh no") })
}

package deployer

import (
	"errors"
	"testing"
	"time"
)

func TestBreakerOpens(t *testing.T) {
	b := NewCircuitBreaker(3, time.Minute)
	fail := func() error { return errors.New("boom") }
	b.Call(fail)
	b.Call(fail)
	b.Call(fail)
	err := b.Call(func() error { return nil })
	if err != ErrCircuitOpen {
		t.Fatalf("expected open, got %v", err)
	}
}

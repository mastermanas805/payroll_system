package clock

import (
	"testing"
	"time"
)

func TestRealClock_Now(t *testing.T) {
	before := time.Now()
	got := RealClock{}.Now()
	after := time.Now()

	if got.Before(before.Add(-2*time.Second)) || got.After(after.Add(2*time.Second)) {
		t.Fatalf("RealClock{}.Now() = %v, want within a couple seconds of %v..%v", got, before, after)
	}
}

func TestRealClock_ImplementsClock(t *testing.T) {
	var c Clock = RealClock{}
	if c.Now().IsZero() {
		t.Fatal("expected non-zero time from RealClock via Clock interface")
	}
}

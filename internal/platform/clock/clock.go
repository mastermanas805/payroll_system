package clock

import "time"

// Clock abstracts "now" so proration/effective-date logic is testable.
type Clock interface {
	Now() time.Time
}

// RealClock is the production Clock, backed by time.Now().
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now() }

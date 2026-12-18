package main

import (
	"slices"
	"time"
)

type Booking struct {
	ID       string    `json:"id"`
	Server   string    `json:"server"`
	Username string    `json:"username"`
	Image    string    `json:"image"`
	Purpose  string    `json:"purpose"`
	StartsAt time.Time `json:"starts_at"`
	// The last day it should be needed, nil if unknown. Nothing ends on that day by itself.
	ExpectedEnd *time.Time `json:"expected_end"`
	EndedAt     *time.Time `json:"ended_at"` // nil until marked as done
}

type State string

const (
	Planned State = "planned" // starts later
	Waiting State = "waiting" // should have started, but an earlier booking is not done
	Active  State = "active"  // has the server
	Done    State = "done"
)

// stateOf is the state of booking i. It expects bookings in start order.
func stateOf(bookings []Booking, i int, now time.Time) State {
	b := bookings[i]
	earlierIsOpen := slices.ContainsFunc(bookings[:i], func(earlier Booking) bool {
		return earlier.Server == b.Server && earlier.EndedAt == nil
	})
	switch {
	case b.EndedAt != nil:
		return Done
	case b.StartsAt.After(now):
		return Planned
	case earlierIsOpen:
		return Waiting
	default:
		return Active
	}
}

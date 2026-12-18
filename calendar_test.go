package main

import (
	"math"
	"testing"
	"time"
)

var zurich = func() *time.Location {
	location, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		panic(err)
	}
	return location
}()

func at(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, zurich) }

func booking(user string, start time.Time) Booking {
	return Booking{Server: "node", Username: user, StartsAt: start}
}

func doneBooking(user string, start, end time.Time) Booking {
	b := booking(user, start)
	b.EndedAt = &end
	return b
}

func TestPlaceBookings(t *testing.T) {
	now := at(16, 12)
	type want struct {
		state    State
		from, to time.Time
	}
	noEnd := time.Time{}

	tests := map[string]struct {
		bookings []Booking
		want     []want
	}{
		"active has no end": {
			[]Booking{booking("a", at(14, 9))},
			[]want{{Active, at(14, 9), noEnd}},
		},
		"active stops where the next one starts": {
			[]Booking{booking("a", at(14, 9)), booking("b", at(18, 9))},
			[]want{{Active, at(14, 9), at(18, 9)}, {Planned, at(18, 9), noEnd}},
		},
		"late booking waits from now": {
			[]Booking{booking("a", at(14, 9)), booking("b", at(15, 9))},
			[]want{{Active, at(14, 9), now}, {Waiting, now, noEnd}},
		},
		"waiting bookings do not hide each other": {
			[]Booking{booking("a", at(14, 9)), booking("b", at(15, 9)), booking("c", at(16, 9))},
			[]want{{Active, at(14, 9), now}, {Waiting, now, at(17, 12)}, {Waiting, at(17, 12), noEnd}},
		},
		"late booking starts when the earlier one is done": {
			[]Booking{doneBooking("a", at(14, 9), at(15, 18)), booking("b", at(15, 9))},
			[]want{{Done, at(14, 9), at(15, 18)}, {Active, at(15, 18), noEnd}},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			spans := placeBookings(test.bookings, now)
			if len(spans) != len(test.want) {
				t.Fatalf("got %d spans, want %d", len(spans), len(test.want))
			}
			for i, want := range test.want {
				got := spans[i]
				if got.state != want.state || !got.from.Equal(want.from) || !got.to.Equal(want.to) {
					t.Errorf("span %d: got %s %v - %v, want %v", i, got.state, got.from, got.to, want)
				}
			}
		})
	}
}

func TestBarsStayInsideTheDaysShown(t *testing.T) {
	bookings := []Booking{
		doneBooking("before", at(1, 9), at(2, 9)),
		booking("running", at(7, 0)),
		booking("after", at(29, 0)),
	}
	calendar := newCalendar(at(14, 0), at(16, 12), []string{"node"}, bookings)

	if active := calendar.Rows[0].Active; active == nil || active.Username != "running" {
		t.Errorf("got active booking %v, want the running one", active)
	}
	bars := calendar.Rows[0].Bars
	if len(bars) != 1 {
		t.Fatalf("got %d bars, want only the running one", len(bars))
	}
	if bar := bars[0]; bar.Left != 0 || bar.Width != 100 {
		t.Errorf("got left %v, width %v", bar.Left, bar.Width)
	}
}

func TestPositionWhenClocksChange(t *testing.T) {
	monday := time.Date(2026, 10, 19, 0, 0, 0, 0, zurich) // clocks change on Sunday 25
	calendar := newCalendar(monday, monday, nil, nil)

	got := calendar.position(time.Date(2026, 10, 26, 12, 0, 0, 0, zurich))
	if want := 7.5 / 14 * 100; math.Abs(got-want) > 1e-9 {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestExpectedEnd(t *testing.T) {
	lastDay := at(17, 0)
	b := booking("a", at(14, 0))
	b.ExpectedEnd = &lastDay

	tests := map[string]struct {
		now      time.Time
		wantLate bool
	}{
		"on the last day": {at(17, 23), false},
		"the day after":   {at(18, 9), true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			calendar := newCalendar(at(14, 0), test.now, []string{"node"}, []Booking{b})
			if got := calendar.IsLate(b); got != test.wantLate {
				t.Errorf("late: got %v, want %v", got, test.wantLate)
			}
			bar := calendar.Rows[0].Bars[0]
			if want := 4.0 / 14 * 100; math.Abs(bar.CertainUntil-want) > 1e-9 {
				t.Errorf("certain until %v, want %v", bar.CertainUntil, want)
			}
			if isLate := bar.LateUntil > bar.CertainUntil; isLate != test.wantLate {
				t.Errorf("late part drawn: got %v, want %v", isLate, test.wantLate)
			}
		})
	}
}

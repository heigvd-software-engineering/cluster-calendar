package main

import "time"

const (
	daysShown = 14
	dayFormat = "2006-01-02"
)

// Calendar is what the page shows: one row per server over two weeks.
type Calendar struct {
	Now  time.Time
	Days []time.Time
	Rows []Row
}

type Row struct {
	Server string
	Active *Booking // has the server, nil when it is in the cluster
	Bars   []Bar
}

// Bar is a booking drawn on its server's row. Left and Width are percentages of the row.
//
// It has up to three parts: the time that is certain, the time it is late, and the time it may go on.
// CertainUntil and LateUntil are where the first two stop, in percent of the bar.
type Bar struct {
	Booking
	State                   State
	Left, Width             float64
	CertainUntil, LateUntil float64
}

// newCalendar expects bookings in start order.
func newCalendar(firstDay, now time.Time, servers []string, bookings []Booking) Calendar {
	calendar := Calendar{Now: now}
	for i := range daysShown {
		calendar.Days = append(calendar.Days, firstDay.AddDate(0, 0, i))
	}

	byServer := map[string][]Booking{}
	for _, b := range bookings {
		byServer[b.Server] = append(byServer[b.Server], b)
	}
	for _, server := range servers {
		spans := placeBookings(byServer[server], now)
		calendar.Rows = append(calendar.Rows, Row{
			Server: server,
			Active: activeBooking(spans),
			Bars:   calendar.drawBars(spans),
		})
	}
	return calendar
}

// span is the time a booking takes on its server's row. A zero to means no end.
type span struct {
	Booking
	state    State
	from, to time.Time
}

// placeBookings puts the bookings of one server one after the other: only one has the server at a time.
func placeBookings(bookings []Booking, now time.Time) []span {
	var spans []span
	var freeAt time.Time
	for i, b := range bookings {
		s := span{Booking: b, state: stateOf(bookings, i, now), from: later(b.StartsAt, freeAt)}
		switch s.state {
		case Done:
			s.to = *b.EndedAt
			freeAt = later(freeAt, s.to)
		case Active:
			freeAt = now
		case Waiting:
			// Its real start is unknown: leave one day so that the next one stays visible
			freeAt = s.from.AddDate(0, 0, 1)
		}
		spans = append(spans, s)
	}

	for i := range len(spans) - 1 {
		if spans[i].to.IsZero() {
			spans[i].to = spans[i+1].from
		}
	}
	return spans
}

func activeBooking(spans []span) *Booking {
	for _, s := range spans {
		if s.state == Active {
			return &s.Booking
		}
	}
	return nil
}

func (c Calendar) drawBars(spans []span) []Bar {
	var bars []Bar
	for _, s := range spans {
		left, right := c.position(s.from), 100.0
		if !s.to.IsZero() {
			right = min(c.position(s.to), 100)
		}
		if right < 0 || left >= 100 {
			continue
		}
		left = max(left, 0)
		bar := Bar{Booking: s.Booking, State: s.state, Left: left, Width: right - left}
		bar.CertainUntil, bar.LateUntil = c.splitBar(s, left, right)
		bars = append(bars, bar)
	}
	return bars
}

// splitBar returns CertainUntil and LateUntil for a bar drawn from left to right.
func (c Calendar) splitBar(s span, left, right float64) (certainUntil, lateUntil float64) {
	certain := left
	switch {
	case s.ExpectedEnd != nil:
		certain = c.expectedEndPosition(s.Booking)
	case s.state == Active:
		certain = c.position(c.Now)
	}
	late := certain
	if s.state == Active {
		late = max(certain, c.position(c.Now))
	}

	percentOfBar := func(position float64) float64 {
		if right <= left {
			return 0
		}
		return min(max((position-left)/(right-left)*100, 0), 100)
	}
	return percentOfBar(certain), percentOfBar(late)
}

// NameOnHatch tells if the solid part of the bar is too short for the name, and the hatched part has more room.
func (b Bar) NameOnHatch() bool {
	const nameWidth = 16 // percentage of the row
	solidWidth := b.Width * b.LateUntil / 100
	return b.State != Done && solidWidth < nameWidth && solidWidth < b.Width-solidWidth
}

// position is where t falls on a row, in percent. Below 0 or above 100 is outside the days shown.
// It counts calendar days, as a day lasts 23 or 25 hours when the clocks change.
func (c Calendar) position(t time.Time) float64 {
	t = t.In(c.Days[0].Location())
	days := utcMidnight(t).Sub(utcMidnight(c.Days[0])).Hours() / 24
	hours := float64(t.Hour()) + float64(t.Minute())/60
	return (days + hours/24) / daysShown * 100
}

// expectedEndPosition is the end of the last day the booking should be needed.
func (c Calendar) expectedEndPosition(b Booking) float64 {
	const oneDay = 100.0 / daysShown
	return c.position(*b.ExpectedEnd) + oneDay
}

// IsLate tells if a booking has passed its expected end.
func (c Calendar) IsLate(b Booking) bool {
	return b.ExpectedEnd != nil && c.position(c.Now) >= c.expectedEndPosition(b)
}

// NowPosition is where the "now" line goes, or -1 if now is not in the days shown.
func (c Calendar) NowPosition() float64 {
	position := c.position(c.Now)
	if position < 0 || position >= 100 {
		return -1
	}
	return position
}

func (c Calendar) Today() string        { return c.Now.Format(dayFormat) }
func (c Calendar) LastDay() time.Time   { return c.Days[daysShown-1] }
func (c Calendar) PreviousWeek() string { return c.Days[0].AddDate(0, 0, -7).Format(dayFormat) }
func (c Calendar) NextWeek() string     { return c.Days[0].AddDate(0, 0, 7).Format(dayFormat) }

func mondayOf(t time.Time) time.Time {
	daysSinceMonday := (int(t.Weekday()) + 6) % 7
	return time.Date(t.Year(), t.Month(), t.Day()-daysSinceMonday, 0, 0, 0, 0, t.Location())
}

func utcMidnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

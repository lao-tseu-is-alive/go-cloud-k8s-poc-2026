package notification

import (
	"time"
	// The digest hours are Europe/Zurich wall-clock hours, whatever zone
	// database the host or the container has.
	_ "time/tzdata"
)

const (
	// DefaultDigestPeriod is the period of a person who chose none, in hours.
	DefaultDigestPeriod = 24
	// DefaultDigestHour is the hour a digest of whole days is sent at.
	DefaultDigestHour = 7
	// MinDigestPeriod and MaxDigestPeriod bound a period: an hour, a week.
	MinDigestPeriod = 1
	// MaxDigestPeriod is a week.
	MaxDigestPeriod = 168
)

// digestZone is the zone of the digest hours.
var digestZone = mustZone("Europe/Zurich")

// digestAnchor is the Monday the periods count from, so a week's digest is
// sent on Mondays.
var digestAnchor = time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC)

// mustZone loads a zone from the embedded database.
func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// Digest is a person's digest period.
type Digest struct {
	// PeriodHours is the period, MinDigestPeriod to MaxDigestPeriod.
	PeriodHours int32 `db:"period_hours"`
	// SendHour is the hour, 0 to 23, the periods start from.
	SendHour int32 `db:"send_hour"`
}

// DefaultDigest is the period of a person who chose none.
func DefaultDigest() Digest {
	return Digest{PeriodHours: DefaultDigestPeriod, SendHour: DefaultDigestHour}
}

// Valid reports whether the period and the hour are in range.
func (d Digest) Valid() bool {
	return d.PeriodHours >= MinDigestPeriod && d.PeriodHours <= MaxDigestPeriod && d.SendHour >= 0 && d.SendHour <= 23
}

// Next is the end of the period now falls in: when its digest is due, on
// the Europe/Zurich wall clock. A period of whole days ends at SendHour (a
// week on Mondays); any other period ends on the wall-clock hours counted
// every PeriodHours from SendHour on the anchor Monday, summer time included.
func (d Digest) Next(now time.Time) time.Time {
	if !d.Valid() {
		d = DefaultDigest()
	}
	if d.PeriodHours%24 == 0 {
		return d.nextDay(now.In(digestZone))
	}
	// Count in wall-clock time (a UTC copy of the local reading), so the
	// boundaries keep their hour when the clocks change.
	local := now.In(digestZone)
	wall := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(), local.Nanosecond(), time.UTC)
	period := time.Duration(d.PeriodHours) * time.Hour
	anchor := digestAnchor.Add(time.Duration(d.SendHour) * time.Hour)
	next := anchor.Add(wall.Sub(anchor) / period * period)
	for {
		due := time.Date(next.Year(), next.Month(), next.Day(), next.Hour(), 0, 0, 0, digestZone)
		if due.After(now) {
			return due
		}
		next = next.Add(period)
	}
}

// nextDay is the next SendHour on a day counted every PeriodHours/24 days
// from the anchor Monday.
func (d Digest) nextDay(local time.Time) time.Time {
	days := int(d.PeriodHours / 24)
	next := time.Date(local.Year(), local.Month(), local.Day(), int(d.SendHour), 0, 0, 0, digestZone)
	since := int(time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC).Sub(digestAnchor).Hours() / 24)
	if k := ((since % days) + days) % days; k != 0 {
		next = next.AddDate(0, 0, days-k)
	}
	if !next.After(local) {
		next = next.AddDate(0, 0, days)
	}
	return next
}

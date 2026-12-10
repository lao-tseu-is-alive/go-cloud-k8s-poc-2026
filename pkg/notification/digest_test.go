package notification

import (
	"testing"
	"time"
)

// TestDigestNext checks when a digest is due: whole days at the hour (a week
// on Mondays), other periods on the hours counted from the send hour, on the
// Swiss wall clock in winter and summer.
func TestDigestNext(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, digestZone)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		digest   Digest
		now, due string
	}{
		{DefaultDigest(), "2026-12-10 06:59", "2026-12-10 07:00"},
		{DefaultDigest(), "2026-12-10 07:00", "2026-12-11 07:00"},
		{DefaultDigest(), "2026-12-10 23:30", "2026-12-11 07:00"},
		{Digest{PeriodHours: 168, SendHour: 7}, "2026-12-10 10:00", "2026-12-14 07:00"}, // Thursday → Monday
		{Digest{PeriodHours: 168, SendHour: 7}, "2026-12-14 06:00", "2026-12-14 07:00"},
		{Digest{PeriodHours: 168, SendHour: 7}, "2026-12-14 07:00", "2026-12-21 07:00"},
		{Digest{PeriodHours: 48, SendHour: 18}, "2026-12-10 10:00", "2026-12-11 18:00"},
		{Digest{PeriodHours: 1, SendHour: 7}, "2026-12-10 10:20", "2026-12-10 11:00"},
		{Digest{PeriodHours: 4, SendHour: 7}, "2026-12-10 10:20", "2026-12-10 11:00"},
		{Digest{PeriodHours: 4, SendHour: 7}, "2026-12-10 11:00", "2026-12-10 15:00"},
		{DefaultDigest(), "2027-03-28 01:00", "2027-03-28 07:00"},                      // the night clocks go forward
		{Digest{PeriodHours: 4, SendHour: 7}, "2026-07-10 10:20", "2026-07-10 11:00"},  // summer time: the same hours
		{Digest{PeriodHours: 4, SendHour: 7}, "2027-03-28 01:00", "2027-03-28 03:00"},  // 02:00 does not exist that night
		{Digest{PeriodHours: 36, SendHour: 7}, "2026-12-10 10:00", "2026-12-11 19:00"}, // not whole days: every 36 h from the anchor
		{Digest{}, "2026-12-10 06:00", "2026-12-10 07:00"},                             // invalid: the default
	} {
		if got := c.digest.Next(at(c.now)); !got.Equal(at(c.due)) {
			t.Errorf("%+v at %s: due %s, want %s", c.digest, c.now, got.In(digestZone).Format("2006-01-02 15:04"), c.due)
		}
	}
}

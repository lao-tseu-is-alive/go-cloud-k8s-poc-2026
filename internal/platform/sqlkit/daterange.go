package sqlkit

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
)

// CalendarTimeZone is the zone whose calendar days the date filters read
// (and core's business reference years follow): the municipality's.
const CalendarTimeZone = "Europe/Zurich"

// DateRange is an inclusive range of calendar days in Europe/Zurich (GLD-074);
// a nil bound leaves that side open.
type DateRange struct {
	// From is the first day kept; nil means unbounded.
	From *time.Time
	// To is the last day kept; nil means unbounded.
	To *time.Time
}

// ParseDateRange parses the YYYY-MM-DD bounds of a list filter, an empty
// bound being open. An invalid day or a range ending before it starts is
// apperr.ErrInvalidInput.
func ParseDateRange(from, to string) (DateRange, error) {
	var r DateRange
	var err error
	if r.From, err = parseDay(from); err != nil {
		return DateRange{}, err
	}
	if r.To, err = parseDay(to); err != nil {
		return DateRange{}, err
	}
	if r.From != nil && r.To != nil && r.To.Before(*r.From) {
		return DateRange{}, fmt.Errorf("%w: the period ends (%s) before it starts (%s)", apperr.ErrInvalidInput, to, from)
	}
	return r, nil
}

// parseDay parses one YYYY-MM-DD day; empty is nil.
func parseDay(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	day, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil, fmt.Errorf("%w: %q is not a YYYY-MM-DD date", apperr.ErrInvalidInput, s)
	}
	return &day, nil
}

// AddTo sets @<name>_from and @<name>_to on args: the day as YYYY-MM-DD, or
// NULL for an open bound.
func (r DateRange) AddTo(args pgx.NamedArgs, name string) pgx.NamedArgs {
	args[name+"_from"], args[name+"_to"] = dayArg(r.From), dayArg(r.To)
	return args
}

// dayArg is the query argument of one bound.
func dayArg(day *time.Time) any {
	if day == nil {
		return nil
	}
	return day.Format(time.DateOnly)
}

// DayRangeSQL keeps the rows whose DATE expr falls within @<name>_from and
// @<name>_to (DateRange.AddTo), both inclusive.
func DayRangeSQL(expr, name string) string {
	return `(@` + name + `_from::date IS NULL OR ` + expr + ` >= @` + name + `_from::date)
  AND (@` + name + `_to::date IS NULL OR ` + expr + ` <= @` + name + `_to::date)`
}

// TimeRangeSQL keeps the rows whose TIMESTAMPTZ expr falls on a day of
// @<name>_from .. @<name>_to (DateRange.AddTo), days read in Europe/Zurich, so
// "until 31 March" keeps the whole of 31 March. The bounds are constants of
// the query, so an index on expr still serves the range.
func TimeRangeSQL(expr, name string) string {
	return `(@` + name + `_from::date IS NULL OR ` + expr + ` >= (@` + name + `_from::date)::timestamp AT TIME ZONE '` + CalendarTimeZone + `')
  AND (@` + name + `_to::date IS NULL OR ` + expr + ` < (@` + name + `_to::date + 1)::timestamp AT TIME ZONE '` + CalendarTimeZone + `')`
}

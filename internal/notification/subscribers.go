package notification

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/timeline"
)

// subscriber is a person following the case, with its digest period.
type subscriber struct {
	// UserID is the person.
	UserID string `db:"user_id"`
	Digest
}

// subscribers are the people following the change's case or its type for
// one of the change's events since before it occurred, each due at the end of its digest period; an
// entry's visibility sets the level they need.
func (c *Consumer) subscribers(ctx context.Context, ch *change) ([]recipient, error) {
	events := ch.events()
	if len(events) == 0 {
		return nil, nil
	}
	rows, err := c.pool.Query(ctx, subscribersSQL, pgx.NamedArgs{
		"case_id": ch.caseID, "events": events, "occurred_at": ch.ev.OccurredAt, "default_period": DefaultDigestPeriod, "default_hour": DefaultDigestHour,
	})
	if err != nil {
		return nil, err
	}
	people, err := pgx.CollectRows(rows, pgx.RowToStructByName[subscriber])
	if err != nil {
		return nil, err
	}
	level := rights.LevelRead
	if ch.entry != nil {
		level = timeline.Visibility(ch.entry.Visibility).Needs()
	}
	now := c.now()
	out := make([]recipient, len(people))
	for i, p := range people {
		due := p.Next(now)
		out[i] = recipient{id: p.UserID, category: CategorySubscription, level: level, due: &due}
	}
	return out, nil
}

// events are the subscription events the change is one of: a SYSTEM entry,
// which repeats another event (a status, a task), is none.
func (ch *change) events() []string {
	switch ch.ev.EventType {
	case "TIMELINE_ENTRY_ADDED":
		if timeline.EntryType(ch.entry.Type) == timeline.TypeSystem {
			return nil
		}
		if ch.entry.citizenAnswer() {
			return []string{string(EventEntryAdded), string(EventCitizenAnswer)}
		}
		return []string{string(EventEntryAdded)}
	case "TIMELINE_ENTRY_VALIDATED":
		return []string{string(EventEntryValidated)}
	case "RELATIONSHIP_LINKED":
		return []string{string(EventDocumentAdded)}
	case "CASE_STATUS_CHANGED":
		return []string{string(EventCaseStatus)}
	case "CASE_CREATED":
		return []string{string(EventCaseOpened)}
	case "TASK_CREATED", "TASK_COMPLETED":
		return []string{string(EventTask)}
	case "CIRCULATION_RESPONDED":
		return []string{string(EventCirculationAnswer)}
	default:
		return nil
	}
}

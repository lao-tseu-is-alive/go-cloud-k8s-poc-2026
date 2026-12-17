package outbox

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
)

// ReadStatus describes the outbox for its administrators: the events by
// state, every consumer of registered (this server's worker, in its order)
// with the given-up events it refused, then those of consumers no longer
// registered, and the latest given-up events.
func ReadStatus(ctx context.Context, q sqlkit.Querier, registered []string) (Status, error) {
	rows, err := q.Query(ctx, outboxCountsSQL)
	if err != nil {
		return Status{}, fmt.Errorf("count outbox events: %w", err)
	}
	status, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[Status])
	if err != nil {
		return Status{}, fmt.Errorf("read outbox counts: %w", err)
	}
	if rows, err = q.Query(ctx, outboxFailedByConsumerSQL); err != nil {
		return Status{}, fmt.Errorf("count failed outbox events: %w", err)
	}
	refused, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[ConsumerStatus])
	if err != nil {
		return Status{}, fmt.Errorf("read failed outbox counts: %w", err)
	}
	status.Consumers = mergeConsumers(registered, refused)
	if rows, err = q.Query(ctx, recentFailedOutboxSQL, pgx.NamedArgs{"limit": recentFailedLimit}); err != nil {
		return Status{}, fmt.Errorf("list failed outbox events: %w", err)
	}
	if status.RecentFailed, err = pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[Event]); err != nil {
		return Status{}, fmt.Errorf("read failed outbox events: %w", err)
	}
	return status, nil
}

// mergeConsumers lists every registered consumer with its given-up events,
// then the consumers of refused no longer registered.
func mergeConsumers(registered []string, refused []ConsumerStatus) []ConsumerStatus {
	failed := make(map[string]int32, len(refused))
	for _, c := range refused {
		failed[c.Name] = c.Failed
	}
	consumers := make([]ConsumerStatus, 0, len(registered)+len(refused))
	for _, name := range registered {
		consumers = append(consumers, ConsumerStatus{Name: name, Failed: failed[name]})
		delete(failed, name)
	}
	for _, c := range refused {
		if _, gone := failed[c.Name]; gone {
			consumers = append(consumers, c)
		}
	}
	return consumers
}

// Replay puts given-up events back in the queue, those of ids or all of them
// when all (exactly one of the two, apperr.ErrInvalidInput otherwise), wakes
// the workers and returns how many.
func Replay(ctx context.Context, q sqlkit.Querier, ids []uuid.UUID, all bool) (int32, error) {
	if all == (len(ids) > 0) {
		return 0, fmt.Errorf("%w: give either event ids or all", apperr.ErrInvalidInput)
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	var replayed int32
	var notified bool
	if err := q.QueryRow(ctx, replayOutboxEventsSQL, pgx.NamedArgs{"ids": ids, "all": all}).Scan(&replayed, &notified); err != nil {
		return 0, fmt.Errorf("replay outbox events: %w", err)
	}
	return replayed, nil
}

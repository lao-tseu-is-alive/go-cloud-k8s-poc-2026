package core

import (
	"context"

	"github.com/google/uuid"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/outbox"
)

// OutboxStatus describes the outbox (GLD-028), registered being the consumers
// of this server's worker (outbox.ReadStatus).
func (r *PostgresRepository) OutboxStatus(ctx context.Context, registered []string) (outbox.Status, error) {
	return outbox.ReadStatus(ctx, r.pool, registered)
}

// ReplayOutbox puts given-up events back in the queue, those of ids or all of
// them, and returns how many (outbox.Replay).
func (r *PostgresRepository) ReplayOutbox(ctx context.Context, ids []uuid.UUID, all bool) (int32, error) {
	return outbox.Replay(ctx, r.pool, ids, all)
}

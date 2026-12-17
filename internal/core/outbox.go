package core

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/outbox"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
)

// insertOutboxEventTx announces the audit event ev to the outbox consumers,
// in the transaction of q (called by InsertAuditEventTx only).
func insertOutboxEventTx(ctx context.Context, q sqlkit.Querier, ev *AuditEvent) error {
	_, err := q.Exec(ctx, insertOutboxEventSQL, pgx.NamedArgs{
		"subject_id":     ev.SubjectID,
		"event_type":     ev.EventType,
		"audit_event_id": ev.ID,
		"payload": map[string]any{
			"subjectId": ev.SubjectID, "eventType": ev.EventType, "auditEventId": ev.ID, "occurredAt": ev.OccurredAt,
		},
		"occurred_at":    ev.OccurredAt,
		"correlation_id": ev.CorrelationID,
		"request_id":     ev.RequestID,
	})
	return err
}

// UseOutboxWorker tells the service which consumers this server's outbox
// worker delivers to and how long it keeps delivered events, for the status.
// Call it once at wiring.
func (s *Service) UseOutboxWorker(w *outbox.Worker) {
	s.outboxConsumers, s.outboxRetention = w.ConsumerNames(), w.Retention()
}

// OutboxRetention is how long this server keeps delivered events.
func (s *Service) OutboxRetention() time.Duration {
	if s.outboxRetention <= 0 {
		return outbox.DefaultRetention
	}
	return s.outboxRetention
}

// OutboxStatus describes the outbox: counts, every consumer of this server's
// worker with the given-up events it refused (and those of consumers no longer
// registered), the latest given-up events.
func (s *Service) OutboxStatus(ctx context.Context) (outbox.Status, error) {
	return s.repo.OutboxStatus(ctx, s.outboxConsumers)
}

// ReplayOutbox puts given-up events back in the queue (those of ids, or all of
// them when all, exactly one of the two) on behalf of operator, and returns how many.
func (s *Service) ReplayOutbox(ctx context.Context, operator string, ids []uuid.UUID, all bool) (int32, error) {
	n, err := s.repo.ReplayOutbox(ctx, ids, all)
	if err != nil {
		return 0, err
	}
	s.log.Info("outbox events replayed", "operator", operator, "replayed", n, "all", all)
	return n, nil
}

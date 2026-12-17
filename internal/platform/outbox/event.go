package outbox

import (
	"time"

	"github.com/google/uuid"
)

// Channel is the PostgreSQL notification channel that wakes the outbox
// workers when an event is written or replayed (GLD-028).
const Channel = "goeland_outbox"

// Outbox delivery settings shared by the worker and the status RPC.
const (
	// MaxAttempts is how many deliveries are tried before an event is
	// given up (failed_at) and left for an administrator to replay.
	MaxAttempts = 10
	// DefaultRetention is how long delivered events are kept.
	DefaultRetention = 7 * 24 * time.Hour
	// outboxFirstRetry and outboxMaxRetry bound the delay before a retry: it
	// grows six-fold per attempt (10 s, 1 min, 6 min, 36 min, then hourly).
	outboxFirstRetry = 10 * time.Second
	outboxMaxRetry   = time.Hour
	// recentFailedLimit bounds the failed events listed by the status.
	recentFailedLimit = 50
)

// Event is a change announced to the outbox consumers (GLD-028): one per
// audit event, written in the same transaction. It carries a reference only
// (subject, type, audit event); a consumer reads the current state itself, so
// a duplicate or a late delivery does no harm.
type Event struct {
	// ID is the event's UUID.
	ID uuid.UUID `db:"id"`
	// SubjectKind is the kind of the audited subject (CASE, DOCUMENT...).
	SubjectKind string `db:"subject_kind"`
	// SubjectID is the audited subject.
	SubjectID uuid.UUID `db:"subject_id"`
	// EventType is the audit event type (CASE_UPDATED, RELATIONSHIP_LINKED...).
	EventType string `db:"event_type"`
	// AuditEventID is the audit event behind it.
	AuditEventID uuid.UUID `db:"audit_event_id"`
	// Payload is the reference as JSON, ready to forward to a message broker.
	Payload map[string]any `db:"payload"`
	// OccurredAt is when the change was made.
	OccurredAt time.Time `db:"occurred_at"`
	// CorrelationID groups the events of one business operation, when set.
	CorrelationID *uuid.UUID `db:"correlation_id"`
	// RequestID is the HTTP request that made the change.
	RequestID string `db:"request_id"`
	// Attempts counts the deliveries tried, the current one included.
	Attempts int32 `db:"attempts"`
	// NextAttemptAt is when a pending event is tried again.
	NextAttemptAt time.Time `db:"next_attempt_at"`
	// PublishedAt is when every consumer accepted it.
	PublishedAt *time.Time `db:"published_at"`
	// FailedAt is when the delivery was given up.
	FailedAt *time.Time `db:"failed_at"`
	// LastError is the error of the last failed attempt, per consumer.
	LastError string `db:"last_error"`
	// FailedConsumers are the consumers whose last attempt failed.
	FailedConsumers []string `db:"failed_consumers"`
}

// ConsumerStatus is the state of one consumer: registered, or gone with given-up events.
type ConsumerStatus struct {
	// Name identifies the consumer.
	Name string `db:"name"`
	// Failed counts the given-up events it refused.
	Failed int32 `db:"failed"`
}

// Status describes the outbox for its administrators.
type Status struct {
	// Pending counts the events waiting for delivery or a retry.
	Pending int32 `db:"pending"`
	// Failed counts the given-up events.
	Failed int32 `db:"failed"`
	// Published counts the delivered events still kept.
	Published int32 `db:"published"`
	// OldestPendingAt is when the oldest pending event occurred.
	OldestPendingAt *time.Time `db:"oldest_pending_at"`
	// Consumers are the consumers registered on this server, in their order, then
	// those no longer registered that still have given-up events.
	Consumers []ConsumerStatus
	// RecentFailed are the latest given-up events, newest first.
	RecentFailed []*Event
}

// RetryDelay is the wait before the next delivery of an event whose
// attempt-th delivery failed: 10 s, then six times longer each time, at most
// an hour.
func RetryDelay(attempt int32) time.Duration {
	delay := outboxFirstRetry
	for i := int32(1); i < attempt && delay < outboxMaxRetry; i++ {
		delay *= 6
	}
	return min(delay, outboxMaxRetry)
}

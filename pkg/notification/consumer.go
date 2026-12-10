package notification

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/core"
)

// ConsumerName names the outbox consumer.
const ConsumerName = "notifications"

const (
	// DefaultMaxAge is the age beyond which an event is no longer notified.
	DefaultMaxAge = time.Hour
	// DefaultSmallUnit is the largest unit whose members are notified when it
	// has no dispatcher.
	DefaultSmallUnit = 3
	// filedEvent marks the timeline entry acknowledging a citizen's filing.
	filedEvent = "PORTAL_REQUEST_FILED"
	// responseEntryType is the timeline type of a citizen's answer (RESPONSE).
	responseEntryType = 5
)

// ConsumerConfig tunes the consumer; zero values take the defaults.
type ConsumerConfig struct {
	// MaxAge is the age beyond which an event is not notified (default 1 h):
	// a backlog, a replay or a generated history never floods anyone.
	MaxAge time.Duration
	// SmallUnit is the largest unit without a dispatcher whose members are
	// notified of its tasks (default 3).
	SmallUnit int
	// MailEnabled reports whether an SMTP relay is configured; without one,
	// every notification is in-app only (SKIPPED).
	MailEnabled bool
}

// Consumer turns outbox events into notification rows (core.OutboxConsumer).
type Consumer struct {
	pool *pgxpool.Pool
	cfg  ConsumerConfig
	log  *slog.Logger
	now  func() time.Time
}

// NewConsumer builds the notifications consumer.
func NewConsumer(pool *pgxpool.Pool, cfg ConsumerConfig, log *slog.Logger) (*Consumer, error) {
	if pool == nil {
		return nil, errors.New("notification consumer: database pool is required")
	}
	if cfg.MaxAge <= 0 {
		cfg.MaxAge = DefaultMaxAge
	}
	if cfg.SmallUnit <= 0 {
		cfg.SmallUnit = DefaultSmallUnit
	}
	if log == nil {
		log = slog.Default()
	}
	return &Consumer{pool: pool, cfg: cfg, log: log, now: time.Now}, nil
}

// Name identifies the consumer.
func (c *Consumer) Name() string { return ConsumerName }

// recipient is one person to notify and why.
type recipient struct {
	id       string
	category Category
	// self allows notifying the operator of the change (a citizen's own
	// filing acknowledgement).
	self bool
}

// auditFacts are what the audit event says about the change.
type auditFacts struct {
	// Operator is who made the change.
	Operator string `db:"actor_user_id"`
	// Metadata are the event's details (task_id, timeline_entry_id).
	Metadata map[string]any `db:"metadata"`
}

// Handle writes the notifications of one event; other events are ignored.
// It is idempotent: a redelivered event finds its rows already written.
func (c *Consumer) Handle(ctx context.Context, ev *core.OutboxEvent) error {
	if ev.SubjectKind != core.SubjectKindCase || c.now().Sub(ev.OccurredAt) > c.cfg.MaxAge {
		return nil
	}
	switch ev.EventType {
	case "TASK_CREATED", "TASK_ASSIGNED", "SHARED_WITH_REQUESTER", "TIMELINE_ENTRY_ADDED":
	default:
		return nil
	}
	rows, err := c.pool.Query(ctx, auditEventSQL, pgx.NamedArgs{"id": ev.AuditEventID})
	if err != nil {
		return fmt.Errorf("notification: read audit event %s: %w", ev.AuditEventID, err)
	}
	facts, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[auditFacts])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("notification: read audit event %s: %w", ev.AuditEventID, err)
	}
	recipients, err := c.recipients(ctx, ev, facts)
	if err != nil {
		return fmt.Errorf("notification: recipients of %s: %w", ev.ID, err)
	}
	for _, r := range recipients {
		if err := c.write(ctx, ev, facts.Operator, r); err != nil {
			return err
		}
	}
	return nil
}

// recipients lists who an event notifies, before the operator and READ filters.
func (c *Consumer) recipients(ctx context.Context, ev *core.OutboxEvent, facts auditFacts) ([]recipient, error) {
	switch ev.EventType {
	case "TASK_CREATED", "TASK_ASSIGNED":
		return c.taskRecipients(ctx, ev.SubjectID, metadataID(facts.Metadata, "task_id"))
	case "SHARED_WITH_REQUESTER":
		return c.citizens(ctx, ev.SubjectID)
	default:
		return c.entryRecipients(ctx, ev.SubjectID, metadataID(facts.Metadata, "timeline_entry_id"))
	}
}

// taskRecipients notifies the assignee of an open task: the person, or the
// dispatchers of the unit, or the members of a small unit without one.
func (c *Consumer) taskRecipients(ctx context.Context, caseID, taskID uuid.UUID) ([]recipient, error) {
	var userID *string
	var unitID *uuid.UUID
	err := c.pool.QueryRow(ctx, openTaskAssigneeSQL, pgx.NamedArgs{"id": taskID, "case_id": caseID}).Scan(&userID, &unitID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, err
	case userID != nil:
		return []recipient{{id: *userID, category: CategoryTaskMine}}, nil
	case unitID == nil:
		return nil, nil
	}
	return c.unitRecipients(ctx, *unitID)
}

// unitRecipients are the dispatchers of a unit, or its members when it has
// none and at most SmallUnit of them.
func (c *Consumer) unitRecipients(ctx context.Context, unitID uuid.UUID) ([]recipient, error) {
	ids, err := c.strings(ctx, unitUsersSQL, pgx.NamedArgs{"type_code": "USER_DISPATCHES_ORG_UNIT", "unit_id": unitID})
	if err != nil || len(ids) > 0 {
		return as(ids, CategoryTaskUnit), err
	}
	members, err := c.strings(ctx, unitUsersSQL, pgx.NamedArgs{"type_code": "USER_MEMBER_OF_ORG_UNIT", "unit_id": unitID})
	if err != nil || len(members) > c.cfg.SmallUnit {
		return nil, err
	}
	return as(members, CategoryTaskUnit), nil
}

// citizens are the requesters of a case holding an active portal account.
func (c *Consumer) citizens(ctx context.Context, caseID uuid.UUID) ([]recipient, error) {
	rows, err := c.pool.Query(ctx, requesterCitizensSQL, pgx.NamedArgs{"case_id": caseID})
	if err != nil {
		return nil, err
	}
	actors, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	out := make([]recipient, len(actors))
	for i, a := range actors {
		out[i] = recipient{id: CitizenRecipient(a), category: CategoryShare}
	}
	return out, nil
}

// entryRecipients handles a timeline entry written by a citizen: its filing
// acknowledgement notifies the citizen, its answer the people working on the
// case (the assignees of its open tasks, else its owner).
func (c *Consumer) entryRecipients(ctx context.Context, caseID, entryID uuid.UUID) ([]recipient, error) {
	var author, event string
	var entryType int16
	err := c.pool.QueryRow(ctx, timelineEntrySQL, pgx.NamedArgs{"id": entryID, "case_id": caseID}).Scan(&author, &entryType, &event)
	if errors.Is(err, pgx.ErrNoRows) || !strings.HasPrefix(author, CitizenPrefix) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	switch {
	case event == filedEvent:
		return []recipient{{id: author, category: CategoryFiled, self: true}}, nil
	case entryType != responseEntryType:
		return nil, nil
	}
	people, err := c.strings(ctx, answerRecipientsSQL, pgx.NamedArgs{"case_id": caseID})
	if err != nil || len(people) > 0 {
		return as(people, CategoryCitizenAnswer), err
	}
	owner, err := c.strings(ctx, caseOwnerSQL, pgx.NamedArgs{"case_id": caseID})
	return as(owner, CategoryCitizenAnswer), err
}

// write records one notification unless the recipient is the operator or an
// employee who may not read the case.
func (c *Consumer) write(ctx context.Context, ev *core.OutboxEvent, operator string, r recipient) error {
	if r.id == "" || (r.id == operator && !r.self) {
		return nil
	}
	if !strings.HasPrefix(r.id, CitizenPrefix) {
		access, err := core.EffectiveAccessTx(ctx, c.pool, r.id, ev.SubjectID)
		if err != nil {
			return fmt.Errorf("notification: access of %s: %w", r.id, err)
		}
		if access.Level < core.LevelRead {
			return nil
		}
	}
	_, err := c.pool.Exec(ctx, insertNotificationSQL, pgx.NamedArgs{
		"audit_event_id": ev.AuditEventID, "recipient_id": r.id, "category": string(r.category),
		"case_id": ev.SubjectID, "mail_enabled": c.cfg.MailEnabled,
	})
	if err != nil {
		return fmt.Errorf("notification: write for %s: %w", r.id, err)
	}
	return nil
}

// strings runs a query returning one text column.
func (c *Consumer) strings(ctx context.Context, sql string, args pgx.NamedArgs) ([]string, error) {
	rows, err := c.pool.Query(ctx, sql, args)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// as gives every id the same category.
func as(ids []string, category Category) []recipient {
	out := make([]recipient, len(ids))
	for i, id := range ids {
		out[i] = recipient{id: id, category: category}
	}
	return out
}

// metadataID reads a UUID the audit metadata names; uuid.Nil when absent.
func metadataID(metadata map[string]any, key string) uuid.UUID {
	s, _ := metadata[key].(string)
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil
	}
	return id
}

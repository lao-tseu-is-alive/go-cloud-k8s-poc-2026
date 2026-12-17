package notification

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/outbox"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/timeline"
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

// Consumer turns outbox events into notification rows (outbox.Consumer).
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
	// level is the level on the case the person needs (READ, or what the
	// timeline entry's visibility needs).
	level rights.Level
	// due, set for a subscriber, is the end of its digest period.
	due *time.Time
}

// auditFacts are what the audit event says about the change.
type auditFacts struct {
	// Operator is who made the change.
	Operator string `db:"actor_user_id"`
	// Metadata are the event's details (task_id, timeline_entry_id).
	Metadata map[string]any `db:"metadata"`
	// AfterState names a linked document's relationship type and case.
	AfterState map[string]any `db:"after_state"`
}

// change is an event being notified: the case it concerns, who made it and,
// for a timeline event, the entry.
type change struct {
	ev     *outbox.Event
	caseID uuid.UUID
	facts  auditFacts
	entry  *entryFacts
}

// roleEvents are notified by role (GLD-102); the subscriptions (GLD-111)
// follow the events change.events maps, which leave out TASK_ASSIGNED and
// SHARED_WITH_REQUESTER.
var roleEvents = []string{"TASK_CREATED", "TASK_ASSIGNED", "SHARED_WITH_REQUESTER", "TIMELINE_ENTRY_ADDED"}

// notifiedEvents are the events the consumer reads.
var notifiedEvents = append([]string{"TIMELINE_ENTRY_VALIDATED", "RELATIONSHIP_LINKED", "CASE_STATUS_CHANGED",
	"CASE_CREATED", "TASK_COMPLETED", "CIRCULATION_RESPONDED"}, roleEvents...)

// Handle writes the notifications of one event: by role first (immediate),
// then to the subscribers (in their digest), one per person; other events
// are ignored. It is idempotent: a redelivered event finds its rows already written.
func (c *Consumer) Handle(ctx context.Context, ev *outbox.Event) error {
	if c.now().Sub(ev.OccurredAt) > c.cfg.MaxAge || !slices.Contains(notifiedEvents, ev.EventType) {
		return nil
	}
	ch, ok, err := c.read(ctx, ev)
	if err != nil || !ok {
		return err
	}
	recipients, err := c.recipients(ctx, ch)
	if err != nil {
		return fmt.Errorf("notification: recipients of %s: %w", ev.ID, err)
	}
	subscribers, err := c.subscribers(ctx, ch)
	if err != nil {
		return fmt.Errorf("notification: subscribers of %s: %w", ev.ID, err)
	}
	for _, r := range append(recipients, subscribers...) {
		if err := c.write(ctx, ch, r); err != nil {
			return err
		}
	}
	return nil
}

// read gathers what the event says: its audit facts, its case (false for a
// change outside a case, such as a link that is not a case's document) and
// the timeline entry it names.
func (c *Consumer) read(ctx context.Context, ev *outbox.Event) (*change, bool, error) {
	rows, err := c.pool.Query(ctx, auditEventSQL, pgx.NamedArgs{"id": ev.AuditEventID})
	if err != nil {
		return nil, false, fmt.Errorf("notification: read audit event %s: %w", ev.AuditEventID, err)
	}
	facts, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[auditFacts])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("notification: read audit event %s: %w", ev.AuditEventID, err)
	}
	ch := &change{ev: ev, facts: facts}
	if ch.caseID = caseOf(ev, facts); ch.caseID == uuid.Nil {
		return nil, false, nil
	}
	if strings.HasPrefix(ev.EventType, "TIMELINE_ENTRY_") {
		if ch.entry, err = c.entry(ctx, ch.caseID, metadataID(facts.Metadata, "timeline_entry_id")); err != nil || ch.entry == nil {
			return nil, false, err
		}
	}
	return ch, true, nil
}

// caseOf is the case an event concerns: its subject, or for a document linked
// to a case (CASE_HAS_DOCUMENT, audited on the case or on the document) that
// case; uuid.Nil otherwise.
func caseOf(ev *outbox.Event, facts auditFacts) uuid.UUID {
	if ev.EventType != "RELATIONSHIP_LINKED" {
		if core.SubjectKind(ev.SubjectKind) == core.SubjectKindCase {
			return ev.SubjectID
		}
		return uuid.Nil
	}
	if kind, _ := facts.AfterState["type"].(string); kind != "CASE_HAS_DOCUMENT" {
		return uuid.Nil
	}
	if core.SubjectKind(ev.SubjectKind) == core.SubjectKindCase {
		return ev.SubjectID
	}
	return metadataID(facts.AfterState, "case")
}

// recipients lists who an event notifies by role, before the operator and
// READ filters.
func (c *Consumer) recipients(ctx context.Context, ch *change) ([]recipient, error) {
	switch ch.ev.EventType {
	case "TASK_CREATED", "TASK_ASSIGNED":
		return c.taskRecipients(ctx, ch.caseID, metadataID(ch.facts.Metadata, "task_id"))
	case "SHARED_WITH_REQUESTER":
		return c.citizens(ctx, ch.caseID)
	case "TIMELINE_ENTRY_ADDED":
		return c.entryRecipients(ctx, ch.caseID, ch.entry)
	default:
		return nil, nil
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

// entryFacts are what a timeline event's entry says.
type entryFacts struct {
	// Author wrote the entry (a citizen's portal: id for its answers).
	Author string `db:"created_by"`
	// Type is the entry type (timeline.EntryType).
	Type int16 `db:"entry_type"`
	// Visibility is the entry's audience (timeline.Visibility).
	Visibility int16 `db:"visibility"`
	// Event is the event its metadata names (PORTAL_REQUEST_FILED).
	Event string `db:"event"`
}

// citizenAnswer reports whether the entry is a citizen's answer.
func (e *entryFacts) citizenAnswer() bool {
	return strings.HasPrefix(e.Author, CitizenPrefix) && timeline.EntryType(e.Type) == timeline.TypeResponse
}

// entry reads a timeline entry of the case; nil when it does not exist.
func (c *Consumer) entry(ctx context.Context, caseID, entryID uuid.UUID) (*entryFacts, error) {
	rows, err := c.pool.Query(ctx, timelineEntrySQL, pgx.NamedArgs{"id": entryID, "case_id": caseID})
	if err != nil {
		return nil, err
	}
	e, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByName[entryFacts])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return e, err
}

// entryRecipients handles a timeline entry written by a citizen: its filing
// acknowledgement notifies the citizen, its answer the people working on the
// case (the assignees of its open tasks, else its owner).
func (c *Consumer) entryRecipients(ctx context.Context, caseID uuid.UUID, e *entryFacts) ([]recipient, error) {
	switch {
	case !strings.HasPrefix(e.Author, CitizenPrefix):
		return nil, nil
	case e.Event == filedEvent:
		return []recipient{{id: e.Author, category: CategoryFiled, self: true}}, nil
	case !e.citizenAnswer():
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
// employee whose level on the case is below the one it needs.
func (c *Consumer) write(ctx context.Context, ch *change, r recipient) error {
	if r.id == "" || (r.id == ch.facts.Operator && !r.self) {
		return nil
	}
	if !strings.HasPrefix(r.id, CitizenPrefix) {
		access, err := rights.EffectiveAccessTx(ctx, c.pool, r.id, ch.caseID)
		if err != nil {
			return fmt.Errorf("notification: access of %s: %w", r.id, err)
		}
		if access.Level < max(r.level, rights.LevelRead) {
			return nil
		}
	}
	_, err := c.pool.Exec(ctx, insertNotificationSQL, pgx.NamedArgs{
		"audit_event_id": ch.ev.AuditEventID, "recipient_id": r.id, "category": string(r.category),
		"case_id": ch.caseID, "mail_enabled": c.cfg.MailEnabled, "digest": r.due != nil, "due": r.due,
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

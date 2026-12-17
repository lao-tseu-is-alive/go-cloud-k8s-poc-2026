package notification

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// CategorySubscription is an event of a case or a type the person follows
// (GLD-111), mailed in its digest.
const CategorySubscription Category = "SUBSCRIPTION"

// SubscriptionEvent is an event a subscription can follow.
type SubscriptionEvent string

const (
	// EventEntryAdded is a new timeline entry (not a SYSTEM one).
	EventEntryAdded SubscriptionEvent = "ENTRY_ADDED"
	// EventEntryValidated is a timeline entry validated.
	EventEntryValidated SubscriptionEvent = "ENTRY_VALIDATED"
	// EventDocumentAdded is a document linked to the case.
	EventDocumentAdded SubscriptionEvent = "DOCUMENT_ADDED"
	// EventCaseStatus is the case's status changed.
	EventCaseStatus SubscriptionEvent = "CASE_STATUS"
	// EventTask is a task created or completed.
	EventTask SubscriptionEvent = "TASK"
	// EventCirculationAnswer is a circulation recipient's answer.
	EventCirculationAnswer SubscriptionEvent = "CIRCULATION_ANSWER"
	// EventCitizenAnswer is a citizen's answer from the portal.
	EventCitizenAnswer SubscriptionEvent = "CITIZEN_ANSWER"
	// EventCaseOpened is a new case of the type (type subscriptions only).
	EventCaseOpened SubscriptionEvent = "CASE_OPENED"
)

// SubscriptionEvents are the events, in display order.
var SubscriptionEvents = []SubscriptionEvent{EventEntryAdded, EventEntryValidated, EventDocumentAdded, EventCaseStatus,
	EventTask, EventCirculationAnswer, EventCitizenAnswer, EventCaseOpened}

// DefaultCaseEvents are followed when a case subscription names none.
var DefaultCaseEvents = []SubscriptionEvent{EventEntryAdded, EventEntryValidated, EventDocumentAdded}

// DefaultTypeEvents are followed when a type subscription names none: every
// event of every case of a type would be a flood.
var DefaultTypeEvents = []SubscriptionEvent{EventCaseOpened}

// Subscription is a case, or a type, a person follows.
type Subscription struct {
	// ID is the subscription UUID.
	ID uuid.UUID `db:"id"`
	// CaseID is the case followed; nil for a type subscription.
	CaseID *uuid.UUID `db:"case_id"`
	// BusinessRef is the case's business reference; empty for a type.
	BusinessRef string `db:"business_ref"`
	// BusinessRefNamespace is the namespace of that reference.
	BusinessRefNamespace string `db:"business_ref_namespace"`
	// CaseTitle is the case's current title; empty for a type.
	CaseTitle string `db:"case_title"`
	// CaseTypeCode is the type followed; empty for a case subscription.
	CaseTypeCode string `db:"case_type_code"`
	// CaseTypeLabel is that type's label.
	CaseTypeLabel string `db:"case_type_label"`
	// Events are the events followed.
	Events []SubscriptionEvent `db:"events"`
	// CreatedAt is when the person subscribed.
	CreatedAt time.Time `db:"created_at"`
	// UpdatedAt is when the events last changed.
	UpdatedAt time.Time `db:"updated_at"`
}

// SubscriptionInput is what to follow: CaseID or CaseTypeCode, and the events
// (empty: the defaults of the target).
type SubscriptionInput struct {
	// CaseID is a case the person may read.
	CaseID *uuid.UUID
	// CaseTypeCode is a case type.
	CaseTypeCode string
	// Events are the events to follow.
	Events []SubscriptionEvent
}

// events validates and completes the input's events, without repeats, in
// the display order of SubscriptionEvents.
func (in SubscriptionInput) events() ([]SubscriptionEvent, error) {
	if (in.CaseID == nil) == (in.CaseTypeCode == "") {
		return nil, fmt.Errorf("%w: follow a case or a case type", apperr.ErrInvalidInput)
	}
	events := in.Events
	if len(events) == 0 {
		events = DefaultTypeEvents
		if in.CaseID != nil {
			events = DefaultCaseEvents
		}
	}
	for _, e := range events {
		if !slices.Contains(SubscriptionEvents, e) {
			return nil, fmt.Errorf("%w: unknown event %q", apperr.ErrInvalidInput, e)
		}
	}
	if in.CaseID != nil && slices.Contains(events, EventCaseOpened) {
		return nil, fmt.Errorf("%w: only a case type subscription follows new cases", apperr.ErrInvalidInput)
	}
	ordered := make([]SubscriptionEvent, 0, len(events))
	for _, e := range SubscriptionEvents {
		if slices.Contains(events, e) {
			ordered = append(ordered, e)
		}
	}
	return ordered, nil
}

// Subscriptions lists the viewer's subscriptions (types first, then cases,
// newest first, a case it may no longer read left out), or the subscription
// of one case when caseID is set, and its digest period.
func (s *Service) Subscriptions(ctx context.Context, viewer rights.Viewer, caseID *uuid.UUID) ([]*Subscription, Digest, error) {
	userID := viewer.UserID
	rows, err := s.pool.Query(ctx, listSubscriptionsSQL, viewer.AddTo(pgx.NamedArgs{"case_id": caseID}))
	if err != nil {
		return nil, Digest{}, fmt.Errorf("list subscriptions: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByName[Subscription])
	if err != nil {
		return nil, Digest{}, fmt.Errorf("list subscriptions: %w", err)
	}
	digest, err := s.digestOf(ctx, s.pool, userID)
	return list, digest, err
}

// Subscribe subscribes a person to a case it may read (ErrNotFound otherwise:
// a case it may not read does not exist for it) or to a case type, or
// changes the events of its subscription.
func (s *Service) Subscribe(ctx context.Context, userID string, in SubscriptionInput) (*Subscription, error) {
	events, err := in.events()
	if err != nil {
		return nil, err
	}
	if in.CaseID != nil {
		access, err := rights.EffectiveAccessTx(ctx, s.pool, userID, *in.CaseID)
		if err != nil {
			return nil, err
		}
		if access.Level < rights.LevelRead {
			return nil, fmt.Errorf("%w: case %s", apperr.ErrNotFound, *in.CaseID)
		}
	}
	codes := make([]string, len(events))
	for i, e := range events {
		codes[i] = string(e)
	}
	args := pgx.NamedArgs{"user_id": userID, "case_id": in.CaseID, "case_type_code": in.CaseTypeCode, "events": codes}
	var id uuid.UUID
	err = s.pool.QueryRow(ctx, upsertSubscriptionSQL, args).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// No row is also a concurrent subscription to the same target that
		// inserted first: once more, the update finds it.
		err = s.pool.QueryRow(ctx, upsertSubscriptionSQL, args).Scan(&id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: no such case or case type", apperr.ErrNotFound)
	} else if err != nil {
		return nil, fmt.Errorf("subscribe: %w", err)
	}
	rows, err := s.pool.Query(ctx, getSubscriptionSQL, pgx.NamedArgs{"id": id})
	if err != nil {
		return nil, fmt.Errorf("read subscription: %w", err)
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByName[Subscription])
}

// Unsubscribe ends one of a person's subscriptions; another person's is
// ErrNotFound. The notifications already written stay.
func (s *Service) Unsubscribe(ctx context.Context, userID string, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, deleteSubscriptionSQL, pgx.NamedArgs{"id": id, "user_id": userID})
	if err != nil {
		return fmt.Errorf("unsubscribe: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: subscription %s", apperr.ErrNotFound, id)
	}
	return nil
}

// SetDigest records a person's digest period and moves the mails already
// waiting for its digest to the new period's end.
func (s *Service) SetDigest(ctx context.Context, userID string, d Digest) (Digest, error) {
	if !d.Valid() {
		return Digest{}, fmt.Errorf("%w: a period of 1 to 168 hours and an hour of 0 to 23", apperr.ErrInvalidInput)
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		args := pgx.NamedArgs{"recipient_id": userID, "period_hours": d.PeriodHours, "send_hour": d.SendHour, "due": d.Next(time.Now())}
		if _, err := tx.Exec(ctx, upsertDigestSQL, args); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, rescheduleDigestSQL, args)
		return err
	})
	if err != nil {
		return Digest{}, fmt.Errorf("record digest: %w", err)
	}
	return d, nil
}

// digestOf reads a person's digest period, the default when it chose none.
func (s *Service) digestOf(ctx context.Context, q sqlkit.Querier, userID string) (Digest, error) {
	rows, err := q.Query(ctx, digestSQL, pgx.NamedArgs{"recipient_id": userID})
	if err != nil {
		return Digest{}, fmt.Errorf("read digest: %w", err)
	}
	d, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Digest])
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultDigest(), nil
	}
	if err != nil {
		return Digest{}, fmt.Errorf("read digest: %w", err)
	}
	return d, nil
}

package notification

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// Service reads a person's notifications and preferences.
type Service struct {
	pool *pgxpool.Pool
	log  *slog.Logger
}

// NewService builds the notification service.
func NewService(pool *pgxpool.Pool, log *slog.Logger) (*Service, error) {
	if pool == nil {
		return nil, errors.New("notification service: database pool is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{pool: pool, log: log}, nil
}

// Reader is who reads notifications: an employee, whose list leaves out the
// cases it may no longer read, or a citizen (Viewer nil, RecipientID from
// CitizenRecipient), whose list holds the requests it is still the requester of.
type Reader struct {
	// RecipientID is the user id, or CitizenRecipient of the citizen's actor.
	RecipientID string
	// Viewer filters an employee's list by READ; nil for a citizen.
	Viewer *rights.Viewer
}

// args are the recipient, READ filter and requester filter arguments of the
// list queries.
func (r Reader) args() pgx.NamedArgs {
	args := pgx.NamedArgs{"recipient_id": r.RecipientID, "citizen_actor": nil}
	if r.Viewer != nil {
		return r.Viewer.AddTo(args)
	}
	if actor, ok := citizenActor(r.RecipientID); ok {
		args["citizen_actor"] = actor
	}
	return rights.Viewer{}.AddTo(args)
}

// ListMine pages a reader's notifications, newest first, with the unread count.
func (s *Service) ListMine(ctx context.Context, r Reader, pageSize int, pageToken string, unreadOnly bool) (*Page, error) {
	limit, offset, err := pageOf(pageSize, pageToken)
	if err != nil {
		return nil, err
	}
	args := r.args()
	args["unread_only"], args["limit"], args["offset"] = unreadOnly, limit+1, offset
	list, err := s.collect(ctx, listMineSQL, args)
	if err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}
	page := &Page{Notifications: list}
	if len(list) > limit {
		page.Notifications, page.NextPageToken = list[:limit], sqlkit.FormatPageToken(offset+limit)
	}
	page.Unread, err = s.unread(ctx, r)
	return page, err
}

// MarkRead marks the listed notifications of the reader read, or all of them,
// and returns its unread count; another person's are never touched.
func (s *Service) MarkRead(ctx context.Context, r Reader, ids []uuid.UUID, all bool) (int32, error) {
	if !all && len(ids) == 0 {
		return 0, fmt.Errorf("%w: name the notifications to mark, or all", apperr.ErrInvalidInput)
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	if _, err := s.pool.Exec(ctx, markReadSQL, pgx.NamedArgs{"recipient_id": r.RecipientID, "ids": ids, "all": all}); err != nil {
		return 0, fmt.Errorf("mark notifications read: %w", err)
	}
	return s.unread(ctx, r)
}

// unread counts the reader's unread notifications.
func (s *Service) unread(ctx context.Context, r Reader) (int32, error) {
	var n int32
	if err := s.pool.QueryRow(ctx, unreadCountSQL, r.args()).Scan(&n); err != nil {
		return 0, fmt.Errorf("count unread notifications: %w", err)
	}
	return n, nil
}

// Preferences returns the person's choice for each of its categories, the
// default (mailed) when it recorded none.
func (s *Service) Preferences(ctx context.Context, recipientID string, categories []Category) ([]Preference, error) {
	rows, err := s.pool.Query(ctx, preferencesSQL, pgx.NamedArgs{"recipient_id": recipientID})
	if err != nil {
		return nil, fmt.Errorf("read preferences: %w", err)
	}
	recorded, err := pgx.CollectRows(rows, pgx.RowToStructByName[Preference])
	if err != nil {
		return nil, fmt.Errorf("read preferences: %w", err)
	}
	out := make([]Preference, len(categories))
	for i, c := range categories {
		out[i] = Preference{Category: c, Email: true}
		if j := slices.IndexFunc(recorded, func(p Preference) bool { return p.Category == c }); j >= 0 {
			out[i].Email = recorded[j].Email
		}
	}
	return out, nil
}

// UpdatePreferences records the person's choices, each for one of its
// categories, and returns them all.
func (s *Service) UpdatePreferences(ctx context.Context, recipientID string, categories []Category, prefs []Preference) ([]Preference, error) {
	for _, p := range prefs {
		if !slices.Contains(categories, p.Category) {
			return nil, fmt.Errorf("%w: category %q is not one of this person's", apperr.ErrInvalidInput, p.Category)
		}
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, p := range prefs {
			args := pgx.NamedArgs{"recipient_id": recipientID, "category": string(p.Category), "email": p.Email}
			if _, err := tx.Exec(ctx, upsertPreferenceSQL, args); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("record preferences: %w", err)
	}
	return s.Preferences(ctx, recipientID, categories)
}

// Backlog reads the state of the mail queue (pending, given up, oldest due),
// which every replica may report since all share the table.
func (s *Service) Backlog(ctx context.Context) (Backlog, error) {
	rows, err := s.pool.Query(ctx, backlogSQL)
	if err != nil {
		return Backlog{}, fmt.Errorf("notification backlog: %w", err)
	}
	b, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Backlog])
	if err != nil {
		return Backlog{}, fmt.Errorf("notification backlog: %w", err)
	}
	return b, nil
}

// ListFailed pages the notifications whose e-mail was given up, newest first.
func (s *Service) ListFailed(ctx context.Context, pageSize int, pageToken string) ([]*Notification, string, error) {
	limit, offset, err := pageOf(pageSize, pageToken)
	if err != nil {
		return nil, "", err
	}
	list, err := s.collect(ctx, listFailedSQL, pgx.NamedArgs{"limit": limit + 1, "offset": offset})
	if err != nil {
		return nil, "", fmt.Errorf("list failed notifications: %w", err)
	}
	if len(list) > limit {
		return list[:limit], sqlkit.FormatPageToken(offset + limit), nil
	}
	return list, "", nil
}

// collect runs a notification list query.
func (s *Service) collect(ctx context.Context, sql string, args pgx.NamedArgs) ([]*Notification, error) {
	rows, err := s.pool.Query(ctx, sql, args)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToAddrOfStructByName[Notification])
}

// pageOf decodes a page request.
func pageOf(pageSize int, pageToken string) (limit, offset int, err error) {
	if limit, err = sqlkit.NormalizePageSize(pageSize); err != nil {
		return 0, 0, err
	}
	offset, err = sqlkit.ParsePageToken(pageToken)
	return limit, offset, err
}

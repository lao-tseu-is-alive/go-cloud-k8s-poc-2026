package notification

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// DefaultSendInterval is how often the sender looks for mails to send.
	DefaultSendInterval = 15 * time.Second
	// DefaultRetention is how long notifications are kept.
	DefaultRetention = 90 * 24 * time.Hour
	// MaxAttempts is the number of sending attempts before giving up.
	MaxAttempts = 6
	// sendBatch is how many mails a sender claims at once.
	sendBatch = 20
	// sendLease is how long a claimed mail stays reserved to its sender.
	sendLease = 5 * time.Minute
)

// SenderConfig tunes the sender; zero values take the defaults.
type SenderConfig struct {
	// PublicURL is the address the SPA is reached at, the base of the links.
	PublicURL string
	// Lang is the language of the mails (fr, de, en; default fr).
	Lang string
	// Interval is how often the sender looks for mails (default 15 s).
	Interval time.Duration
	// Retention is how long notifications are kept (default 90 days).
	Retention time.Duration
}

// Sender mails the pending notifications and purges the old ones.
type Sender struct {
	pool   *pgxpool.Pool
	mailer Mailer
	cfg    SenderConfig
	log    *slog.Logger
}

// NewSender builds a sender; mailer nil means no relay: the sender only purges.
func NewSender(pool *pgxpool.Pool, mailer Mailer, cfg SenderConfig, log *slog.Logger) (*Sender, error) {
	if pool == nil {
		return nil, errors.New("notification sender: database pool is required")
	}
	if mailer != nil && cfg.PublicURL == "" {
		return nil, errors.New("notification sender: the public URL is required to write the links")
	}
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultSendInterval
	}
	if cfg.Retention <= 0 {
		cfg.Retention = DefaultRetention
	}
	if cfg.Lang == "" {
		cfg.Lang = DefaultLang
	}
	if log == nil {
		log = slog.Default()
	}
	return &Sender{pool: pool, mailer: mailer, cfg: cfg, log: log}, nil
}

// Run sends and purges every Interval until ctx is cancelled. Every replica
// may run it: mails are claimed with FOR UPDATE SKIP LOCKED and a lease.
func (s *Sender) Run(ctx context.Context) {
	s.log.Info("notification sender started", "interval", s.cfg.Interval.String(), "mail", s.mailer != nil)
	ticker := time.NewTicker(s.cfg.Interval)
	defer ticker.Stop()
	for {
		if _, err := s.SendDue(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("notification sender", "error", err)
		}
		if _, err := s.pool.Exec(ctx, purgeSQL, pgx.NamedArgs{"retention": s.cfg.Retention.String()}); err != nil && ctx.Err() == nil {
			s.log.Error("notification purge", "error", err)
		}
		select {
		case <-ctx.Done():
			s.log.Info("notification sender stopped")
			return
		case <-ticker.C:
		}
	}
}

// claimed is a notification leased for sending.
type claimed struct {
	// ID is the notification.
	ID uuid.UUID `db:"id"`
	// RecipientID is the employee's operator id or the citizen's portal: id.
	RecipientID string `db:"recipient_id"`
	// Category says what the mail tells.
	Category Category `db:"category"`
	// CaseID is the case concerned.
	CaseID uuid.UUID `db:"case_id"`
	// Attempts counts the tries made, this one included.
	Attempts int32 `db:"attempts"`
}

// SendDue mails the due notifications, batch after batch, and returns how
// many it handled (sent, skipped or failed).
func (s *Sender) SendDue(ctx context.Context) (int, error) {
	if s.mailer == nil {
		return 0, nil
	}
	total := 0
	for ctx.Err() == nil {
		rows, err := s.pool.Query(ctx, claimToSendSQL, pgx.NamedArgs{"lease": sendLease.String(), "batch": sendBatch})
		if err != nil {
			return total, fmt.Errorf("claim notifications: %w", err)
		}
		batch, err := pgx.CollectRows(rows, pgx.RowToStructByName[claimed])
		if err != nil {
			return total, fmt.Errorf("claim notifications: %w", err)
		}
		for _, n := range batch {
			if err := s.send(ctx, n); err != nil {
				return total, err
			}
			total++
		}
		if len(batch) < sendBatch {
			break
		}
	}
	return total, nil
}

// send renders and mails one notification and records the outcome; only a
// database error is returned.
func (s *Sender) send(ctx context.Context, n claimed) error {
	actor, citizen := citizenActor(n.RecipientID)
	var actorID *uuid.UUID
	if citizen {
		actorID = &actor
	}
	rows, err := s.pool.Query(ctx, messageFactsSQL, pgx.NamedArgs{"case_id": n.CaseID, "recipient_id": n.RecipientID, "actor_id": actorID})
	if err != nil {
		return fmt.Errorf("notification %s: read facts: %w", n.ID, err)
	}
	facts, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[messageFacts])
	if err != nil {
		return fmt.Errorf("notification %s: read facts: %w", n.ID, err)
	}
	if facts.EmailTo == "" {
		_, err := s.pool.Exec(ctx, markSkippedSQL, pgx.NamedArgs{"id": n.ID})
		return err
	}
	link := Link(s.cfg.PublicURL, citizen, n.CaseID, facts.BusinessRefNamespace, facts.BusinessRef)
	sendErr := s.mailer.Send(ctx, render(s.cfg.Lang, n.Category, facts, link))
	if sendErr == nil {
		_, err := s.pool.Exec(ctx, markSentSQL, pgx.NamedArgs{"id": n.ID, "email_to": facts.EmailTo})
		return err
	}
	giveUp := n.Attempts >= MaxAttempts
	s.log.Warn("notification mail failed", "notification_id", n.ID, "attempt", n.Attempts, "give_up", giveUp, "error", sendErr)
	_, err = s.pool.Exec(ctx, markRetrySQL, pgx.NamedArgs{
		"id": n.ID, "give_up": giveUp, "next_attempt_at": time.Now().Add(backoff(n.Attempts)),
		"email_to": facts.EmailTo, "last_error": sendErr.Error(),
	})
	return err
}

// backoff is the delay before the next attempt: 1, 4, 16, 64 minutes..., at most 6 h.
func backoff(attempts int32) time.Duration {
	d := time.Minute
	for i := int32(1); i < attempts && d < 6*time.Hour; i++ {
		d *= 4
	}
	return min(d, 6*time.Hour)
}

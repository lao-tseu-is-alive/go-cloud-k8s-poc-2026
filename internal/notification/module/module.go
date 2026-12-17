// Package module provides an importable, bundleable Module for the Goéland
// notifications (GLD-102).
//
// The notification tables are bootstrapped by the core module migrations. The
// module wires the NotificationService handler, the outbox consumer that
// writes the notifications (to register in the outbox worker) and the sender
// that mails them in the background.
package module

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/outbox"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

const defaultRequestTimeout = 10 * time.Second

// Config holds notification-module-specific configuration.
type Config struct {
	// RequestTimeout is the per-RPC deadline enforced by the timeout interceptor. Defaults to 10s.
	RequestTimeout time.Duration
	// RemoteSender says another process mails the notifications
	// (`goeland-server notify`, GLD-112): the consumer marks them to
	// mail without a Mailer here, and Run returns at once.
	RemoteSender bool
	// Consumer tunes the outbox consumer (its MailEnabled is set from Mailer
	// and RemoteSender).
	Consumer notification.ConsumerConfig
	// Sender tunes the sender (public URL, language, interval, retention).
	Sender notification.SenderConfig
}

func (c Config) requestTimeout() time.Duration {
	if c.RequestTimeout <= 0 {
		return defaultRequestTimeout
	}
	return c.RequestTimeout
}

// Deps holds cross-cutting dependencies.
type Deps struct {
	// Pool is the shared PostgreSQL pool; required.
	Pool *pgxpool.Pool
	// Verifier authenticates bearer tokens for the auth interceptor; required.
	Verifier authadapter.TokenVerifier
	// Mailer sends the mails; nil keeps the notifications in-app only.
	Mailer notification.Mailer
	// Logger receives module logs; nil falls back to slog.Default.
	Logger *slog.Logger
}

// Module encapsulates the notifications: service, consumer, sender and handler.
type Module struct {
	cfg      Config
	deps     Deps
	service  *notification.Service
	consumer *notification.Consumer
	sender   *notification.Sender
	connect  *notification.ConnectServer
}

// New creates a fully wired notification Module ready to register routes.
func New(_ context.Context, cfg Config, deps Deps) (*Module, error) {
	if deps.Pool == nil {
		return nil, fmt.Errorf("notification module: database pool is required")
	}
	if deps.Verifier == nil {
		return nil, fmt.Errorf("notification module: token verifier is required")
	}
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	svc, err := notification.NewService(deps.Pool, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("notification module: service init: %w", err)
	}
	if cfg.RemoteSender && deps.Mailer != nil {
		return nil, fmt.Errorf("notification module: a remote sender excludes a mailer here")
	}
	cfg.Consumer.MailEnabled = deps.Mailer != nil || cfg.RemoteSender
	consumer, err := notification.NewConsumer(deps.Pool, cfg.Consumer, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("notification module: consumer init: %w", err)
	}
	sender, err := notification.NewSender(deps.Pool, deps.Mailer, cfg.Sender, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("notification module: sender init: %w", err)
	}
	authz, err := rights.NewAuthorizer(deps.Pool, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("notification module: authorizer init: %w", err)
	}
	cs, err := notification.NewConnectServer(svc, authz, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("notification module: connect server init: %w", err)
	}
	return &Module{cfg: cfg, deps: deps, service: svc, consumer: consumer, sender: sender, connect: cs}, nil
}

// Service exposes the notification service (the backlog metrics, tests).
func (m *Module) Service() *notification.Service { return m.service }

// Consumer is the outbox consumer to register in the outbox worker.
func (m *Module) Consumer() outbox.Consumer { return m.consumer }

// Sender exposes the sender (tests).
func (m *Module) Sender() *notification.Sender { return m.sender }

// Run runs the sender until ctx is cancelled, or returns at once when another
// process mails the notifications (RemoteSender).
func (m *Module) Run(ctx context.Context) {
	if m.cfg.RemoteSender {
		m.deps.Logger.Info("notification sender not started: goeland-server notify mails the notifications")
		return
	}
	m.sender.Run(ctx)
}

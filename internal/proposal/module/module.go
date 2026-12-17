// Package module provides an importable, bundleable Module for the Goéland
// AI proposal domain (GLD-030).
//
// The ai_action table is bootstrapped by the core module migrations, like
// every table; this module has no migrations of its own. It wires the proposal
// repository, service and Connect handler on top of a shared pool.
package module

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/proposal"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

const defaultRequestTimeout = 10 * time.Second

// Config holds proposal-module-specific configuration.
type Config struct {
	// RequestTimeout is the per-RPC deadline enforced by the timeout interceptor. Defaults to 10s.
	RequestTimeout time.Duration
}

func (c Config) requestTimeout() time.Duration {
	if c.RequestTimeout <= 0 {
		return defaultRequestTimeout
	}
	return c.RequestTimeout
}

// Deps holds cross-cutting dependencies. The proposal domain reuses the core,
// task and circulation primitives through their exported transaction helpers.
type Deps struct {
	// Pool is the shared PostgreSQL pool; required.
	Pool *pgxpool.Pool
	// Verifier authenticates bearer tokens for the auth interceptor; required.
	Verifier authadapter.TokenVerifier
	// Logger receives module logs; nil falls back to slog.Default.
	Logger *slog.Logger
}

// Module encapsulates the proposal domain: repository, service and Connect handler.
type Module struct {
	cfg     Config
	deps    Deps
	service *proposal.Service
	connect *proposal.ConnectServer
}

// New creates a fully wired proposal Module ready to register routes.
func New(_ context.Context, cfg Config, deps Deps) (*Module, error) {
	if deps.Pool == nil {
		return nil, fmt.Errorf("proposal module: database pool is required")
	}
	if deps.Verifier == nil {
		return nil, fmt.Errorf("proposal module: token verifier is required")
	}
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}

	repo, err := proposal.NewPostgresRepository(deps.Pool, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("proposal module: storage init: %w", err)
	}
	svc, err := proposal.NewService(repo, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("proposal module: service init: %w", err)
	}
	authz, err := rights.NewAuthorizer(deps.Pool, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("proposal module: authorizer init: %w", err)
	}
	cs, err := proposal.NewConnectServer(svc, authz, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("proposal module: connect server init: %w", err)
	}

	return &Module{cfg: cfg, deps: deps, service: svc, connect: cs}, nil
}

// Service exposes the proposal service (used by tests and cross-module composition).
func (m *Module) Service() *proposal.Service { return m.service }

// Start is a placeholder for future background workers.
func (m *Module) Start(_ context.Context) error { return nil }

// Stop is a placeholder for graceful shutdown of future background workers.
func (m *Module) Stop(_ context.Context) error { return nil }

package runtimekit

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	coremodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/module"
)

// OpenPool opens a pgx pool of at most maxConns connections; tracer, when
// not nil, traces every query (GLD-010).
func OpenPool(ctx context.Context, databaseURL string, maxConns int32, tracer pgx.QueryTracer) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	poolConfig.MaxConns = maxConns
	// JIT compilation costs ~100-150 ms on the capped search queries, whose
	// cost estimates cross jit_above_cost while they run in tens of
	// milliseconds (GLD-053): interactive requests never gain from it.
	poolConfig.ConnConfig.RuntimeParams["jit"] = "off"
	// The searches use optional filters (@query = '' OR ...): after five runs of
	// a prepared statement PostgreSQL may switch to a generic plan, blind to the
	// values, which took a text search from 0.2 s to 2.3 s (GLD-053).
	poolConfig.ConnConfig.RuntimeParams["plan_cache_mode"] = "force_custom_plan"
	poolConfig.ConnConfig.Tracer = tracer
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("open database pool: %w", err)
	}
	return pool, nil
}

// DefaultDBConnectTimeout bounds how long startup waits for the database (a
// pod may start before its database accepts connections).
const DefaultDBConnectTimeout = 60 * time.Second

// DBConnectTimeoutFromEnv reads GOELAND_DB_CONNECT_TIMEOUT_SECONDS (0-600,
// default 60; 0 makes a single attempt).
func DBConnectTimeoutFromEnv() (time.Duration, error) {
	seconds, err := EnvInt64InRange("GOELAND_DB_CONNECT_TIMEOUT_SECONDS", int64(DefaultDBConnectTimeout/time.Second), 0, 600)
	return time.Duration(seconds) * time.Second, err
}

// WaitForDatabase retries ping with a growing delay (0.5 s doubling, at most
// 5 s) until it succeeds or timeout passes, for a process that starts before
// its database accepts connections. A zero timeout makes a single attempt. It
// stops early when ctx is cancelled.
func WaitForDatabase(ctx context.Context, ping func(context.Context) error, timeout time.Duration, log *slog.Logger) error {
	deadline := time.Now().Add(timeout)
	delay := 500 * time.Millisecond
	for attempt := 1; ; attempt++ {
		err := ping(ctx)
		if err == nil {
			return nil
		}
		if time.Now().Add(delay).After(deadline) {
			return fmt.Errorf("ping database: %w", err)
		}
		log.Warn("database not reachable yet, retrying", "attempt", attempt, "retry_in", delay.String(), "error", err)
		select {
		case <-ctx.Done():
			return fmt.Errorf("ping database: %w", ctx.Err())
		case <-time.After(delay):
		}
		delay = min(delay*2, 5*time.Second)
	}
}

// VerifySchema checks that no migration is pending, for a process that runs
// as the runtime role and never migrates (GLD-046), and warns when that role
// could alter the schema.
func VerifySchema(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	pending, err := coremodule.PendingMigrations(ctx, pool)
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		return fmt.Errorf("database schema is behind this binary: %d migration(s) pending, from %s; run `goeland-server migrate` as the schema owner", len(pending), pending[0])
	}
	canAlter, err := coremodule.CanAlterSchema(ctx, pool)
	if err != nil {
		return err
	}
	if canAlter {
		log.Warn("the runtime database role owns the schema or is a superuser: it could alter it or drop the audit triggers; run the server as a role granted by `goeland-server migrate` (GOELAND_DB_APP_ROLE)")
	}
	log.Info("database schema up to date (GOELAND_DB_MIGRATE=verify)")
	return nil
}

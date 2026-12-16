package app

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/version"
)

// startupWorkBudget bounds the startup work after the database answered:
// migrations, module wiring and the first queries.
const startupWorkBudget = 60 * time.Second

// traceFlushTimeout bounds the export of the last spans at shutdown.
const traceFlushTimeout = 5 * time.Second

// Serve runs the server (`goeland-server` without a command) until SIGINT or
// SIGTERM, serving frontend (the built SPA) at "/", and returns the exit code.
func Serve(frontend fs.FS) int {
	config, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "goeland-server configuration error:", err)
		return 1
	}
	config.spa = frontend
	log := slog.New(observability.NewTraceLogHandler(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: config.LogLevel})))
	slog.SetDefault(log)
	log.Info("starting goeland server",
		"app", version.AppName,
		"version", version.Version,
		"revision", version.Revision,
		"build", version.BuildStamp,
		"listen", config.HTTP.ListenAddress,
		"auth_mode", config.Auth.Mode,
	)

	// SIGINT / SIGTERM stop the server, and also a startup still waiting for its
	// database. Startup may take the database wait plus the migration budget.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownTracing, err := observability.SetupTracing(ctx, log)
	if err != nil {
		log.Error("failed to set up tracing", "error", err)
		return 1
	}
	defer flushTraces(ctx, shutdownTracing, log)
	startupCtx, startupCancel := context.WithTimeout(ctx, config.DB.ConnectTimeout+startupWorkBudget)
	app, err := newApplication(startupCtx, config, log)
	startupCancel()
	if err != nil {
		log.Error("failed to initialize goeland server", "error", err)
		return 1
	}
	defer app.close()

	listener, err := net.Listen("tcp", config.HTTP.ListenAddress)
	if err != nil {
		log.Error("failed to listen", "error", err)
		return 1
	}
	log.Info("goeland server listening", "address", listener.Addr().String())
	metricsListener, err := listenMetrics(config.HTTP.MetricsAddress)
	if err != nil {
		log.Error("failed to listen for metrics", "error", err)
		return 1
	}
	if metricsListener != nil {
		log.Info("metrics listening", "address", metricsListener.Addr().String())
	}

	if err := app.serve(ctx, listener, metricsListener, config.HTTP.ShutdownPeriod); err != nil {
		log.Error("goeland server stopped with error", "error", err)
		return 1
	}
	log.Info("goeland server stopped")
	return 0
}

// Migrate runs `goeland-server migrate` and returns the exit code.
func Migrate() int {
	cfg, err := loadMigrateConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "goeland-server migrate configuration error:", err)
		return 1
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	log.Info("goeland migrate", "app", version.AppName, "version", version.Version, "revision", version.Revision)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runMigrate(ctx, cfg, log); err != nil {
		log.Error("migration failed", "error", err)
		return 1
	}
	return 0
}

// flushTraces sends the spans still buffered before the process exits.
func flushTraces(ctx context.Context, shutdown func(context.Context) error, log *slog.Logger) {
	flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), traceFlushTimeout)
	defer cancel()
	if err := shutdown(flushCtx); err != nil {
		log.Warn("failed to flush traces", "error", err)
	}
}

// listenMetrics opens the metrics listener, or returns nil when the metrics
// are off (GOELAND_METRICS_ADDRESS empty).
func listenMetrics(address string) (net.Listener, error) {
	if address == "" {
		return nil, nil
	}
	return net.Listen("tcp", address)
}

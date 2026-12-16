// Command goeland-notify mails the notifications that the Goéland servers
// leave to it (GOELAND_NOTIFY_SENDER=worker, GLD-112), so that only this
// process holds the SMTP relay's credentials and may reach it. It embeds no
// SPA and no API: the database, the relay, the base of the links and the
// language are all it reads.
//
// Usage:
//
//	goeland-notify            one pass: send the due mails, purge the old
//	                          notifications, exit (for cron or a systemd timer)
//	goeland-notify -watch     the same pass every 15 s until SIGINT or SIGTERM,
//	                          with /health, /readiness and /metrics on
//	                          GOELAND_NOTIFY_WORKER_ADDRESS (for Kubernetes)
//	goeland-notify -version   print "goeland-notify: <app> v<Version> (revision <rev>, built <stamp>)" and exit
//
// Every state of a mail lives in the notification table (attempts, next
// attempt, lease), so passes at any interval, even overlapping, are safe.
// Exit status of a pass: 0 done, 1 an error (configuration, database,
// schema behind the binary), 2 the relay refused every mail it was given.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/runtimekit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/version"
)

// The exit statuses of goeland-notify.
const (
	exitOK = 0
	// exitError: configuration, database or schema.
	exitError = 1
	// exitRelayRefused: the relay refused every mail of the pass (retried later).
	exitRelayRefused = 2
)

// defaultWorkerAddress is where -watch answers its probes and serves its
// metrics: loopback, beside a server on the same machine.
const defaultWorkerAddress = "127.0.0.1:8090"

// poolSize bounds the connections: one sending loop.
const poolSize = 2

// config is what goeland-notify reads from the environment.
type config struct {
	// DatabaseURL connects as the runtime role; it carries a password and must never be logged.
	DatabaseURL string
	// LogLevel is LOG_LEVEL.
	LogLevel slog.Level
	// ListenAddress serves the probes and metrics of -watch
	// (GOELAND_NOTIFY_WORKER_ADDRESS, default 127.0.0.1:8090).
	ListenAddress string
	// DBConnectTimeout bounds the wait for the database (GOELAND_DB_CONNECT_TIMEOUT_SECONDS).
	DBConnectTimeout time.Duration
	// SMTP is the relay (GOELAND_SMTP_*), required.
	SMTP notification.SMTPConfig
	// PublicURL is the base of the mails' links (GOELAND_PUBLIC_URL), required.
	PublicURL string
	// Lang is the language of the mails (GOELAND_NOTIFY_LANG).
	Lang string
}

func main() {
	watch := flag.Bool("watch", false, "send every 15 s until stopped, with probes and metrics, instead of one pass")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Printf("goeland-notify: %s v%s (revision %s, built %s)\n", version.AppNameKebab, version.Version, version.Revision, version.BuildStamp)
		return
	}
	if flag.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "goeland-notify: unexpected arguments (usage: goeland-notify [-watch] [-version])")
		os.Exit(exitError)
	}
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "goeland-notify configuration error:", err)
		os.Exit(exitError)
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, cfg, *watch, log))
}

// loadConfig reads the settings with the server's readers and rules: in demo
// mode the relay must be on loopback. It ignores GOELAND_NOTIFY_SENDER, which
// tells the server to leave the mails to goeland-notify.
func loadConfig() (config, error) {
	databaseURL, err := runtimekit.DatabaseURLFromEnv()
	if err != nil {
		return config{}, err
	}
	authMode := runtimekit.AuthModeFromEnv()
	if err := runtimekit.CheckDatabaseTransport(databaseURL, authMode); err != nil {
		return config{}, err
	}
	cfg := config{DatabaseURL: databaseURL, ListenAddress: runtimekit.EnvOrDefault("GOELAND_NOTIFY_WORKER_ADDRESS", defaultWorkerAddress)}
	if _, _, err := net.SplitHostPort(cfg.ListenAddress); err != nil {
		return config{}, fmt.Errorf("GOELAND_NOTIFY_WORKER_ADDRESS must be host:port: %w", err)
	}
	if cfg.LogLevel, err = runtimekit.ParseLogLevel(runtimekit.EnvOrDefault("LOG_LEVEL", "info")); err != nil {
		return config{}, err
	}
	if cfg.DBConnectTimeout, err = runtimekit.DBConnectTimeoutFromEnv(); err != nil {
		return config{}, err
	}
	if cfg.Lang, err = runtimekit.NotifyLangFromEnv(); err != nil {
		return config{}, err
	}
	if cfg.PublicURL, err = runtimekit.PublicURLFromEnv(); err != nil {
		return config{}, err
	}
	if cfg.SMTP, err = runtimekit.SMTPFromEnv(authMode, cfg.PublicURL); err != nil {
		return config{}, err
	}
	if cfg.SMTP.Host == "" {
		return config{}, errors.New("GOELAND_SMTP_HOST is required: goeland-notify mails the notifications")
	}
	return cfg, nil
}

// run builds the SMTP mailer, then makes one pass or watches; it returns the
// exit status.
func run(ctx context.Context, cfg config, watch bool, log *slog.Logger) int {
	mailer, err := notification.NewSMTPMailer(cfg.SMTP)
	if err != nil {
		log.Error("goeland-notify", "error", err)
		return exitError
	}
	if !watch {
		return runOnce(ctx, cfg, mailer, log)
	}
	listener, err := net.Listen("tcp", cfg.ListenAddress)
	if err != nil {
		log.Error("goeland-notify: listen", "error", err)
		return exitError
	}
	if err := runWatch(ctx, cfg, listener, mailer, log); err != nil {
		log.Error("goeland-notify stopped with error", "error", err)
		return exitError
	}
	return exitOK
}

// connect opens the pool, waits for the database and checks the schema
// (never migrates: run `goeland-server migrate` first), then builds the
// sender; the caller closes the pool.
func connect(ctx context.Context, cfg config, mailer notification.Mailer, log *slog.Logger) (*notification.Sender, *pgxpool.Pool, error) {
	pool, err := runtimekit.OpenPool(ctx, cfg.DatabaseURL, poolSize, nil)
	if err != nil {
		return nil, nil, err
	}
	sender, err := prepare(ctx, cfg, pool, mailer, log)
	if err != nil {
		pool.Close()
		return nil, nil, err
	}
	return sender, pool, nil
}

// prepare waits for the database, checks the schema and builds the sender.
func prepare(ctx context.Context, cfg config, pool *pgxpool.Pool, mailer notification.Mailer, log *slog.Logger) (*notification.Sender, error) {
	if err := runtimekit.WaitForDatabase(ctx, pool.Ping, cfg.DBConnectTimeout, log); err != nil {
		return nil, err
	}
	if err := runtimekit.VerifySchema(ctx, pool, log); err != nil {
		return nil, err
	}
	return notification.NewSender(pool, mailer, notification.SenderConfig{PublicURL: cfg.PublicURL, Lang: cfg.Lang}, log)
}

// runOnce makes one pass and returns the exit status: exitRelayRefused when
// the relay refused every mail it was given, so cron or systemd show it.
func runOnce(ctx context.Context, cfg config, mailer notification.Mailer, log *slog.Logger) int {
	sender, pool, err := connect(ctx, cfg, mailer, log)
	if err != nil {
		log.Error("goeland-notify", "error", err)
		return exitError
	}
	defer pool.Close()
	round, err := sender.RunOnce(ctx)
	log.Info("goeland-notify pass", "version", version.Version, "sent", round.Sent, "skipped", round.Skipped,
		"failed", round.Failed, "purged", round.Purged)
	status := passStatus(round, err)
	switch status {
	case exitError:
		log.Error("goeland-notify", "error", err)
	case exitRelayRefused:
		log.Error("goeland-notify: the relay refused every mail of the pass; they will be retried")
	}
	return status
}

// passStatus is the exit status of a pass: an error, the relay refusing every
// mail it was given, or done (nothing due counts as done).
func passStatus(round notification.Round, err error) int {
	switch {
	case err != nil:
		return exitError
	case round.Failed > 0 && round.Sent == 0:
		return exitRelayRefused
	default:
		return exitOK
	}
}

// runWatch sends every 15 s until ctx is cancelled, answering /health,
// /readiness and /metrics on listener meanwhile; it closes listener.
func runWatch(ctx context.Context, cfg config, listener net.Listener, mailer notification.Mailer, log *slog.Logger) error {
	defer func() { _ = listener.Close() }()
	log.Info("goeland-notify watching", "version", version.Version, "listen", listener.Addr().String(),
		"smtp_host", cfg.SMTP.Host, "lang", cfg.Lang)
	sender, pool, err := connect(ctx, cfg, mailer, log)
	if err != nil {
		return err
	}
	defer pool.Close()
	registry, err := runtimekit.RegistryOf(runtimekit.ProcessCollectors(pool)...)
	if err != nil {
		return fmt.Errorf("metrics registry: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", runtimekit.HealthHandler)
	mux.HandleFunc("GET /readiness", runtimekit.ReadinessHandler(pool))
	mux.Handle("GET /metrics", runtimekit.MetricsHandler(registry, log))
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	sender.Run(ctx)
	_ = server.Close()
	if err := <-served; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("probe server: %w", err)
	}
	return nil
}

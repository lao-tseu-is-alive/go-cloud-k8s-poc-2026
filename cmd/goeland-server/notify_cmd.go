package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	coremodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/dbrun"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/envconf"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/version"
)

// The exit statuses of `goeland-server notify`.
const (
	notifyExitOK = 0
	// notifyExitError: arguments, configuration, database or schema.
	notifyExitError = 1
	// notifyExitRelayRefused: the relay refused every mail of the pass (retried later).
	notifyExitRelayRefused = 2
)

// defaultNotifyWorkerAddress is where -watch answers its probes and serves
// its metrics: loopback, beside a server on the same machine.
const defaultNotifyWorkerAddress = "127.0.0.1:8090"

// notifyPoolSize bounds the connections: one sending loop.
const notifyPoolSize = 2

// notifyConfig is what `goeland-server notify` reads from the environment.
type notifyConfig struct {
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

// notifyMain runs `goeland-server notify [-watch]`, the notification mail
// sender that the servers leave the mails to (GOELAND_NOTIFY_SENDER=worker,
// GLD-112): the only process holding the SMTP relay's credentials, which its
// own deployment (pod, systemd unit or cron entry) gives it alone. Without
// -watch it makes one pass (send the due mails, purge the old notifications)
// and exits, for cron or a systemd timer; with -watch it makes a pass every
// 15 s until SIGINT or SIGTERM, with /health, /readiness and /metrics on
// GOELAND_NOTIFY_WORKER_ADDRESS (for Kubernetes). Every state of a mail lives
// in the notification table (attempts, next attempt, lease), so passes at any
// interval, even overlapping, are safe. It returns the exit status: 0 done, 1
// an error, 2 the relay refused every mail it was given.
func notifyMain(args []string) int {
	flags := flag.NewFlagSet("goeland-server notify", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	watch := flags.Bool("watch", false, "send every 15 s until stopped, with probes and metrics, instead of one pass")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "goeland-server notify: usage: goeland-server notify [-watch]")
		return notifyExitError
	}
	cfg, err := loadNotifyConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "goeland-server notify configuration error:", err)
		return notifyExitError
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runNotify(ctx, cfg, *watch, log)
}

// loadNotifyConfig reads the settings with the server's readers and rules: in
// demo mode the relay must be on loopback. It ignores GOELAND_NOTIFY_SENDER,
// which tells the server to leave the mails to this command.
func loadNotifyConfig() (notifyConfig, error) {
	databaseURL, err := dbrun.DatabaseURLFromEnv()
	if err != nil {
		return notifyConfig{}, err
	}
	authMode := envconf.AuthModeFromEnv()
	if err := dbrun.CheckDatabaseTransport(databaseURL, authMode); err != nil {
		return notifyConfig{}, err
	}
	cfg := notifyConfig{DatabaseURL: databaseURL, ListenAddress: envconf.EnvOrDefault("GOELAND_NOTIFY_WORKER_ADDRESS", defaultNotifyWorkerAddress)}
	if _, _, err := net.SplitHostPort(cfg.ListenAddress); err != nil {
		return notifyConfig{}, fmt.Errorf("GOELAND_NOTIFY_WORKER_ADDRESS must be host:port: %w", err)
	}
	if cfg.LogLevel, err = envconf.ParseLogLevel(envconf.EnvOrDefault("LOG_LEVEL", "info")); err != nil {
		return notifyConfig{}, err
	}
	if cfg.DBConnectTimeout, err = dbrun.DBConnectTimeoutFromEnv(); err != nil {
		return notifyConfig{}, err
	}
	if cfg.Lang, err = notifyLangFromEnv(); err != nil {
		return notifyConfig{}, err
	}
	if cfg.PublicURL, err = envconf.PublicURLFromEnv(); err != nil {
		return notifyConfig{}, err
	}
	if cfg.SMTP, err = smtpFromEnv(authMode, cfg.PublicURL); err != nil {
		return notifyConfig{}, err
	}
	if cfg.SMTP.Host == "" {
		return notifyConfig{}, errors.New("GOELAND_SMTP_HOST is required: goeland-server notify mails the notifications")
	}
	return cfg, nil
}

// runNotify builds the SMTP mailer, then makes one pass or watches; it
// returns the exit status.
func runNotify(ctx context.Context, cfg notifyConfig, watch bool, log *slog.Logger) int {
	mailer, err := notification.NewSMTPMailer(cfg.SMTP)
	if err != nil {
		log.Error("goeland-server notify", "error", err)
		return notifyExitError
	}
	if !watch {
		return runNotifyOnce(ctx, cfg, mailer, log)
	}
	listener, err := net.Listen("tcp", cfg.ListenAddress)
	if err != nil {
		log.Error("goeland-server notify: listen", "error", err)
		return notifyExitError
	}
	if err := runNotifyWatch(ctx, cfg, listener, mailer, log); err != nil {
		log.Error("goeland-server notify stopped with error", "error", err)
		return notifyExitError
	}
	return notifyExitOK
}

// connectNotifySender opens the pool, waits for the database and checks the
// schema (never migrates: run `goeland-server migrate` first), then builds
// the sender; the caller closes the pool.
func connectNotifySender(ctx context.Context, cfg notifyConfig, mailer notification.Mailer, log *slog.Logger) (*notification.Sender, *pgxpool.Pool, error) {
	pool, err := dbrun.OpenPool(ctx, cfg.DatabaseURL, notifyPoolSize, nil)
	if err != nil {
		return nil, nil, err
	}
	sender, err := prepareNotifySender(ctx, cfg, pool, mailer, log)
	if err != nil {
		pool.Close()
		return nil, nil, err
	}
	return sender, pool, nil
}

// prepareNotifySender waits for the database, checks the schema and builds
// the sender.
func prepareNotifySender(ctx context.Context, cfg notifyConfig, pool *pgxpool.Pool, mailer notification.Mailer, log *slog.Logger) (*notification.Sender, error) {
	if err := dbrun.WaitForDatabase(ctx, pool.Ping, cfg.DBConnectTimeout, log); err != nil {
		return nil, err
	}
	if err := coremodule.VerifySchema(ctx, pool, log); err != nil {
		return nil, err
	}
	return notification.NewSender(pool, mailer, notification.SenderConfig{PublicURL: cfg.PublicURL, Lang: cfg.Lang}, log)
}

// runNotifyOnce makes one pass and returns the exit status:
// notifyExitRelayRefused when the relay refused every mail it was given, so
// cron or systemd show it.
func runNotifyOnce(ctx context.Context, cfg notifyConfig, mailer notification.Mailer, log *slog.Logger) int {
	sender, pool, err := connectNotifySender(ctx, cfg, mailer, log)
	if err != nil {
		log.Error("goeland-server notify", "error", err)
		return notifyExitError
	}
	defer pool.Close()
	round, err := sender.RunOnce(ctx)
	log.Info("goeland-server notify pass", "version", version.Version, "sent", round.Sent, "skipped", round.Skipped,
		"failed", round.Failed, "purged", round.Purged)
	status := notifyPassStatus(round, err)
	switch status {
	case notifyExitError:
		log.Error("goeland-server notify", "error", err)
	case notifyExitRelayRefused:
		log.Error("goeland-server notify: the relay refused every mail of the pass; they will be retried")
	}
	return status
}

// notifyPassStatus is the exit status of a pass: an error, the relay refusing
// every mail it was given, or done (nothing due counts as done).
func notifyPassStatus(round notification.Round, err error) int {
	switch {
	case err != nil:
		return notifyExitError
	case round.Failed > 0 && round.Sent == 0:
		return notifyExitRelayRefused
	default:
		return notifyExitOK
	}
}

// runNotifyWatch sends every 15 s until ctx is cancelled, answering /health,
// /readiness and /metrics on listener meanwhile; it closes listener.
func runNotifyWatch(ctx context.Context, cfg notifyConfig, listener net.Listener, mailer notification.Mailer, log *slog.Logger) error {
	defer func() { _ = listener.Close() }()
	log.Info("goeland-server notify watching", "version", version.Version, "listen", listener.Addr().String(),
		"smtp_host", cfg.SMTP.Host, "lang", cfg.Lang)
	sender, pool, err := connectNotifySender(ctx, cfg, mailer, log)
	if err != nil {
		return err
	}
	defer pool.Close()
	registry, err := observability.RegistryOf(observability.ProcessCollectors(pool)...)
	if err != nil {
		return fmt.Errorf("metrics registry: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", observability.HealthHandler)
	mux.HandleFunc("GET /readiness", observability.ReadinessHandler(pool))
	mux.Handle("GET /metrics", observability.MetricsHandler(registry, log))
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

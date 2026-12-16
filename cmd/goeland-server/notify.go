package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	notificationmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/runtimekit"
)

// The values of GOELAND_NOTIFY_SENDER (GLD-112).
const (
	// notifySenderServe: serve mails the notifications itself (default).
	notifySenderServe = "serve"
	// notifySenderWorker: goeland-notify (cmd/goeland-notify) mails them.
	notifySenderWorker = "worker"
)

// readNotificationSettings reads who mails the notifications
// (GOELAND_NOTIFY_SENDER), their language (GOELAND_NOTIFY_LANG) and, when
// serve mails them, the SMTP relay (smtpFromEnv). When the worker mails them
// (GLD-112), serve refuses any GOELAND_SMTP_* setting: only the worker holds
// the relay's credentials.
func (c *serverConfig) readNotificationSettings() error {
	lang, err := runtimekit.NotifyLangFromEnv()
	if err != nil {
		return err
	}
	c.NotifyLang = lang
	c.NotifySender = strings.ToLower(runtimekit.EnvOrDefault("GOELAND_NOTIFY_SENDER", notifySenderServe))
	switch c.NotifySender {
	case notifySenderServe:
		c.SMTP, err = runtimekit.SMTPFromEnv(c.AuthMode, c.PublicURL)
		return err
	case notifySenderWorker:
		for _, name := range runtimekit.SMTPVariables {
			if os.Getenv(name) != "" {
				return fmt.Errorf("%s must not be set when GOELAND_NOTIFY_SENDER=worker: only goeland-notify holds the relay's settings", name)
			}
		}
		return nil
	default:
		return fmt.Errorf("GOELAND_NOTIFY_SENDER must be %s or %s", notifySenderServe, notifySenderWorker)
	}
}

// notificationsMailed reports whether the notifications are mailed, by serve
// through its relay or by goeland-notify.
func (c serverConfig) notificationsMailed() bool {
	return c.SMTP.Host != "" || c.NotifySender == notifySenderWorker
}

// buildNotificationModule builds the notifications (GLD-102): the service,
// the outbox consumer and the sender, mailing through the SMTP relay when one
// is configured, or leaving the mails to goeland-notify (GLD-112).
func buildNotificationModule(ctx context.Context, config serverConfig, pool *pgxpool.Pool, verifier authadapter.TokenVerifier, log *slog.Logger) (*notificationmodule.Module, error) {
	var mailer notification.Mailer
	if config.SMTP.Host != "" {
		m, err := notification.NewSMTPMailer(config.SMTP)
		if err != nil {
			return nil, fmt.Errorf("notification mailer: %w", err)
		}
		mailer = m
	}
	log.Info("notifications", "mail", config.notificationsMailed(), "sender", config.NotifySender, "smtp_host", config.SMTP.Host, "lang", config.NotifyLang)
	mod, err := notificationmodule.New(ctx, notificationmodule.Config{
		RequestTimeout: config.RequestTimeout,
		RemoteSender:   config.NotifySender == notifySenderWorker,
		Sender:         notification.SenderConfig{PublicURL: config.PublicURL, Lang: config.NotifyLang},
	}, notificationmodule.Deps{Pool: pool, Verifier: verifier, Mailer: mailer, Logger: log})
	if err != nil {
		return nil, fmt.Errorf("notification module: %w", err)
	}
	return mod, nil
}

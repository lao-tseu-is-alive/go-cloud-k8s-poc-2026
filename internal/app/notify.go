package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	notificationmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/envconf"
)

// The values of GOELAND_NOTIFY_SENDER (GLD-112).
const (
	// notifySenderServe: serve mails the notifications itself (default).
	notifySenderServe = "serve"
	// notifySenderWorker: `goeland-server notify`, run apart, mails them.
	notifySenderWorker = "worker"
)

// readNotify fills the Notify subject: who mails the notifications
// (GOELAND_NOTIFY_SENDER), their language (GOELAND_NOTIFY_LANG) and, when
// serve mails them, the SMTP relay (smtpFromEnv). When the worker mails them
// (GLD-112), serve refuses any GOELAND_SMTP_* setting: only the worker holds
// the relay's credentials.
func (c *serverConfig) readNotify() error {
	lang, err := notifyLangFromEnv()
	if err != nil {
		return err
	}
	c.Notify.Lang = lang
	c.Notify.Sender = strings.ToLower(envconf.EnvOrDefault("GOELAND_NOTIFY_SENDER", notifySenderServe))
	switch c.Notify.Sender {
	case notifySenderServe:
		c.Notify.SMTP, err = smtpFromEnv(c.Auth.Mode, c.Frontend.PublicURL)
		return err
	case notifySenderWorker:
		for _, name := range notification.SMTPVariables {
			if os.Getenv(name) != "" {
				return fmt.Errorf("%s must not be set when GOELAND_NOTIFY_SENDER=worker: only goeland-server notify holds the relay's settings", name)
			}
		}
		return nil
	default:
		return fmt.Errorf("GOELAND_NOTIFY_SENDER must be %s or %s", notifySenderServe, notifySenderWorker)
	}
}

// mailed reports whether the notifications are mailed, by serve
// through its relay or by `goeland-server notify`.
func (n notifySettings) mailed() bool {
	return n.SMTP.Host != "" || n.Sender == notifySenderWorker
}

// buildNotificationModule builds the notifications (GLD-102): the service,
// the outbox consumer and the sender, mailing through the SMTP relay when one
// is configured, or leaving the mails to `goeland-server notify` (GLD-112).
func buildNotificationModule(ctx context.Context, config serverConfig, pool *pgxpool.Pool, verifier authadapter.TokenVerifier, log *slog.Logger) (*notificationmodule.Module, error) {
	var mailer notification.Mailer
	if config.Notify.SMTP.Host != "" {
		m, err := notification.NewSMTPMailer(config.Notify.SMTP)
		if err != nil {
			return nil, fmt.Errorf("notification mailer: %w", err)
		}
		mailer = m
	}
	log.Info("notifications", "mail", config.Notify.mailed(), "sender", config.Notify.Sender, "smtp_host", config.Notify.SMTP.Host, "lang", config.Notify.Lang)
	mod, err := notificationmodule.New(ctx, notificationmodule.Config{
		RequestTimeout: config.HTTP.RequestTimeout,
		RemoteSender:   config.Notify.Sender == notifySenderWorker,
		Sender:         notification.SenderConfig{PublicURL: config.Frontend.PublicURL, Lang: config.Notify.Lang},
	}, notificationmodule.Deps{Pool: pool, Verifier: verifier, Mailer: mailer, Logger: log})
	if err != nil {
		return nil, fmt.Errorf("notification module: %w", err)
	}
	return mod, nil
}

// notifyLangFromEnv reads GOELAND_NOTIFY_LANG: fr (default), de or en.
func notifyLangFromEnv() (string, error) {
	lang := strings.ToLower(envconf.EnvOrDefault("GOELAND_NOTIFY_LANG", notification.DefaultLang))
	if !slices.Contains(notification.Languages(), lang) {
		return "", fmt.Errorf("GOELAND_NOTIFY_LANG must be one of %s", strings.Join(notification.Languages(), ", "))
	}
	return lang, nil
}

// smtpFromEnv reads the SMTP relay (GOELAND_SMTP_HOST, _PORT, _USER,
// _PASSWORD, _FROM); an empty host means none. A relay needs a sender and
// publicURL (the base of the links); in demo mode it must be a loopback host
// (a local catcher), so no mail of the demo ever leaves the machine (GLD-102).
func smtpFromEnv(authMode, publicURL string) (notification.SMTPConfig, error) {
	host := strings.TrimSpace(os.Getenv("GOELAND_SMTP_HOST"))
	if host == "" {
		return notification.SMTPConfig{}, nil
	}
	port, err := envconf.EnvInt64InRange("GOELAND_SMTP_PORT", notification.DefaultSMTPPort, 1, 65535)
	if err != nil {
		return notification.SMTPConfig{}, err
	}
	loopback := envconf.IsLoopbackHost(host)
	if authMode == envconf.AuthModeDemo && !loopback {
		return notification.SMTPConfig{}, fmt.Errorf("GOELAND_SMTP_HOST must be a loopback host in demo mode: the demo's mails never leave the machine")
	}
	if publicURL == "" {
		return notification.SMTPConfig{}, fmt.Errorf("GOELAND_SMTP_HOST needs GOELAND_PUBLIC_URL, the base of the links in the mails")
	}
	cfg := notification.SMTPConfig{
		Host: host, Port: int(port), Username: os.Getenv("GOELAND_SMTP_USER"), Password: os.Getenv("GOELAND_SMTP_PASSWORD"),
		From: strings.TrimSpace(os.Getenv("GOELAND_SMTP_FROM")), Loopback: loopback,
	}
	if _, err := notification.NewSMTPMailer(cfg); err != nil {
		return notification.SMTPConfig{}, fmt.Errorf("GOELAND_SMTP_*: %w", err)
	}
	return cfg, nil
}

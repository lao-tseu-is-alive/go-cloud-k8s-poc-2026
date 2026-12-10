package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/notification"
	notificationmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/notification/module"
)

// defaultSMTPPort is the submission port, which requires STARTTLS.
const defaultSMTPPort = 587

// readNotificationSettings reads the SMTP relay of the notifications
// (GOELAND_SMTP_HOST, _PORT, _USER, _PASSWORD, _FROM) and their language
// (GOELAND_NOTIFY_LANG). A relay needs a sender and GOELAND_PUBLIC_URL (the
// base of the links); in demo mode it must be a loopback host (a local
// catcher), so no mail of the demo ever leaves the machine (GLD-102).
func (c *serverConfig) readNotificationSettings() error {
	c.NotifyLang = strings.ToLower(envOrDefault("GOELAND_NOTIFY_LANG", notification.DefaultLang))
	if !slices.Contains(notification.Languages(), c.NotifyLang) {
		return fmt.Errorf("GOELAND_NOTIFY_LANG must be one of %s", strings.Join(notification.Languages(), ", "))
	}
	host := strings.TrimSpace(os.Getenv("GOELAND_SMTP_HOST"))
	if host == "" {
		return nil
	}
	port, err := envInt64InRange("GOELAND_SMTP_PORT", defaultSMTPPort, 1, 65535)
	if err != nil {
		return err
	}
	loopback := isLoopbackHost(host)
	if c.AuthMode == authModeDemo && !loopback {
		return fmt.Errorf("GOELAND_SMTP_HOST must be a loopback host in demo mode: the demo's mails never leave the machine")
	}
	if c.PublicURL == "" {
		return fmt.Errorf("GOELAND_SMTP_HOST needs GOELAND_PUBLIC_URL, the base of the links in the mails")
	}
	c.SMTP = notification.SMTPConfig{
		Host: host, Port: int(port), Username: os.Getenv("GOELAND_SMTP_USER"), Password: os.Getenv("GOELAND_SMTP_PASSWORD"),
		From: strings.TrimSpace(os.Getenv("GOELAND_SMTP_FROM")), Loopback: loopback,
	}
	if _, err := notification.NewSMTPMailer(c.SMTP); err != nil {
		return fmt.Errorf("GOELAND_SMTP_*: %w", err)
	}
	return nil
}

// buildNotificationModule builds the notifications (GLD-102): the service,
// the outbox consumer and the sender, mailing through the SMTP relay when one
// is configured.
func buildNotificationModule(ctx context.Context, config serverConfig, pool *pgxpool.Pool, verifier authadapter.TokenVerifier, log *slog.Logger) (*notificationmodule.Module, error) {
	var mailer notification.Mailer
	if config.SMTP.Host != "" {
		m, err := notification.NewSMTPMailer(config.SMTP)
		if err != nil {
			return nil, fmt.Errorf("notification mailer: %w", err)
		}
		mailer = m
	}
	log.Info("notifications", "mail", mailer != nil, "smtp_host", config.SMTP.Host, "lang", config.NotifyLang)
	mod, err := notificationmodule.New(ctx, notificationmodule.Config{
		RequestTimeout: config.RequestTimeout,
		Sender:         notification.SenderConfig{PublicURL: config.PublicURL, Lang: config.NotifyLang},
	}, notificationmodule.Deps{Pool: pool, Verifier: verifier, Mailer: mailer, Logger: log})
	if err != nil {
		return nil, fmt.Errorf("notification module: %w", err)
	}
	return mod, nil
}

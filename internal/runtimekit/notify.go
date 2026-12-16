package runtimekit

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
)

// DefaultSMTPPort is the submission port, which requires STARTTLS.
const DefaultSMTPPort = 587

// SMTPVariables are the settings of the relay, which only the process that
// mails may hold (GLD-112).
var SMTPVariables = []string{"GOELAND_SMTP_HOST", "GOELAND_SMTP_PORT", "GOELAND_SMTP_USER", "GOELAND_SMTP_PASSWORD", "GOELAND_SMTP_FROM"}

// NotifyLangFromEnv reads GOELAND_NOTIFY_LANG: fr (default), de or en.
func NotifyLangFromEnv() (string, error) {
	lang := strings.ToLower(EnvOrDefault("GOELAND_NOTIFY_LANG", notification.DefaultLang))
	if !slices.Contains(notification.Languages(), lang) {
		return "", fmt.Errorf("GOELAND_NOTIFY_LANG must be one of %s", strings.Join(notification.Languages(), ", "))
	}
	return lang, nil
}

// SMTPFromEnv reads the SMTP relay (GOELAND_SMTP_HOST, _PORT, _USER,
// _PASSWORD, _FROM); an empty host means none. A relay needs a sender and
// publicURL (the base of the links); in demo mode it must be a loopback host
// (a local catcher), so no mail of the demo ever leaves the machine (GLD-102).
func SMTPFromEnv(authMode, publicURL string) (notification.SMTPConfig, error) {
	host := strings.TrimSpace(os.Getenv("GOELAND_SMTP_HOST"))
	if host == "" {
		return notification.SMTPConfig{}, nil
	}
	port, err := EnvInt64InRange("GOELAND_SMTP_PORT", DefaultSMTPPort, 1, 65535)
	if err != nil {
		return notification.SMTPConfig{}, err
	}
	loopback := IsLoopbackHost(host)
	if authMode == AuthModeDemo && !loopback {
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

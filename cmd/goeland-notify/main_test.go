package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/coretest"
	coremodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/runtimekit"
)

// notifyEnv lists every variable goeland-notify reads, blanked by setEnv.
var notifyEnv = []string{
	"DATABASE_URL", "DB_HOST", "DB_NAME", "DB_PASSWORD", "DB_PORT", "DB_SSL_MODE", "DB_USER", "GOELAND_AUTH_MODE",
	"GOELAND_DB_INSECURE_TRANSPORT", "GOELAND_DB_CONNECT_TIMEOUT_SECONDS", "GOELAND_NOTIFY_WORKER_ADDRESS", "GOELAND_NOTIFY_LANG",
	"GOELAND_PUBLIC_URL", "GOELAND_NOTIFY_SENDER", "LOG_LEVEL", "PGSSLMODE",
	"GOELAND_SMTP_HOST", "GOELAND_SMTP_PORT", "GOELAND_SMTP_USER", "GOELAND_SMTP_PASSWORD", "GOELAND_SMTP_FROM",
}

// setEnv blanks the environment of goeland-notify, then sets values; a
// database password placeholder is always present.
func setEnv(t *testing.T, values map[string]string) {
	t.Helper()
	for _, name := range notifyEnv {
		t.Setenv(name, "")
	}
	t.Setenv("DB_PASSWORD", "<db-password>")
	for name, value := range values {
		t.Setenv(name, value)
	}
}

// TestLoadConfig checks the settings: the relay is required, read with the
// server's rules (the demo's loopback rule included), and
// GOELAND_NOTIFY_SENDER, meant for the server, is ignored.
func TestLoadConfig(t *testing.T) {
	setEnv(t, map[string]string{"GOELAND_NOTIFY_SENDER": "worker", "GOELAND_SMTP_HOST": "smtp.example.ch", "GOELAND_SMTP_USER": "goeland",
		"GOELAND_SMTP_PASSWORD": "<smtp-password>", "GOELAND_SMTP_FROM": "Goeland <noreply@example.ch>", "GOELAND_PUBLIC_URL": "https://goeland.example.ch/",
		"GOELAND_NOTIFY_LANG": "en", "GOELAND_AUTH_MODE": "dev"})
	cfg, err := loadConfig()
	if err != nil || cfg.SMTP.Host != "smtp.example.ch" || cfg.SMTP.Port != runtimekit.DefaultSMTPPort || cfg.PublicURL != "https://goeland.example.ch" ||
		cfg.Lang != "en" || cfg.ListenAddress != defaultWorkerAddress || cfg.DBConnectTimeout != runtimekit.DefaultDBConnectTimeout {
		t.Fatalf("goeland-notify reads the relay: %+v %v", cfg, err)
	}
	for want, values := range map[string]map[string]string{
		"GOELAND_SMTP_HOST is required":         {"GOELAND_PUBLIC_URL": "https://goeland.example.ch", "GOELAND_AUTH_MODE": "dev"},
		"needs GOELAND_PUBLIC_URL":              {"GOELAND_SMTP_HOST": "smtp.example.ch", "GOELAND_SMTP_FROM": "noreply@example.ch", "GOELAND_AUTH_MODE": "dev"},
		"loopback host in demo mode":            {"GOELAND_AUTH_MODE": "demo", "GOELAND_SMTP_HOST": "smtp.example.ch", "GOELAND_SMTP_FROM": "noreply@example.ch", "GOELAND_PUBLIC_URL": "https://demo.example.org"},
		"GOELAND_NOTIFY_WORKER_ADDRESS must be": {"GOELAND_NOTIFY_WORKER_ADDRESS": "8090", "GOELAND_AUTH_MODE": "dev"},
		"must verify the server":                {"DB_HOST": "db.example.ch"},
		"GOELAND_NOTIFY_LANG must be one of":    {"GOELAND_NOTIFY_LANG": "it", "GOELAND_AUTH_MODE": "dev"},
	} {
		setEnv(t, values)
		if _, err := loadConfig(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error containing %q, got %v", want, err)
		}
	}
}

// TestPassStatus checks the exit status of a pass seen by cron or systemd.
func TestPassStatus(t *testing.T) {
	for _, c := range []struct {
		round notification.Round
		err   error
		want  int
	}{
		{notification.Round{}, nil, exitOK},
		{notification.Round{Sent: 2, Failed: 1}, nil, exitOK},
		{notification.Round{Skipped: 3}, nil, exitOK},
		{notification.Round{Failed: 2}, nil, exitRelayRefused},
		{notification.Round{Sent: 1}, errors.New("database gone"), exitError},
	} {
		if got := passStatus(c.round, c.err); got != c.want {
			t.Errorf("passStatus(%+v, %v) = %d, want %d", c.round, c.err, got, c.want)
		}
	}
}

// capturingMailer accepts every mail.
type capturingMailer struct {
	mu   sync.Mutex
	sent int
}

// Send counts msg.
func (m *capturingMailer) Send(context.Context, notification.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent++
	return nil
}

// TestOnDatabase runs both modes as the runtime role on a migrated database:
// one pass ends with status 0, and -watch answers its probes and metrics,
// then stops cleanly. The sending itself is covered by internal/integration.
func TestOnDatabase(t *testing.T) {
	ownerDSN := coretest.TestDatabaseURL(t, "goeland-notify test")
	owner, err := pgxpool.New(context.Background(), ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	if err := coremodule.Migrate(context.Background(), owner); err != nil {
		t.Fatal(err)
	}
	cfg := config{DatabaseURL: coretest.RuntimeRoleURL(t, owner, ownerDSN), PublicURL: "https://goeland.example", Lang: "fr", DBConnectTimeout: 5 * time.Second}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	if status := runOnce(context.Background(), cfg, &capturingMailer{}, quiet); status != exitOK {
		t.Fatalf("one pass: status %d", status)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- runWatch(ctx, cfg, listener, &capturingMailer{}, quiet) }()
	base := "http://" + listener.Addr().String()
	for path, want := range map[string]string{"/health": `"ok"`, "/readiness": `"ready"`, "/metrics": "goeland_build_info"} {
		assertEventually(t, base+path, want)
	}
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("-watch stops cleanly: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("-watch did not stop")
	}
}

// assertEventually polls url until it answers 200 with want in its body: the
// probes start once the schema is checked.
func assertEventually(t *testing.T, url, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, err := http.Get(url)
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && strings.Contains(string(body), want) {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET %s never answered %q (last error %v)", url, want, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

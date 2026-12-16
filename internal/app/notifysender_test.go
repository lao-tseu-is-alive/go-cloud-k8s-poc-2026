package app

import (
	"context"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/coretest"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
)

// TestNotifySenderWorkerMode covers the server's side of GLD-112 as the
// runtime role: with GOELAND_NOTIFY_SENDER=worker it writes the notification
// of a task to mail without a relay, runs no sender, and its metrics show
// the mail waiting (`goeland-server notify` sends it, notify_cmd_test.go).
func TestNotifySenderWorkerMode(t *testing.T) {
	dsn := runtimeDatabaseURL(t, coretest.TestDatabaseURL(t, "notify sender test"))
	ctx := context.Background()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	base := 950_000 + rand.Int64N(40_000)
	start := func(token string, userID int64, name string, admin bool, sender string) (*application, *httptest.Server) {
		cfg := serverConfig{Storage: storageSettings{Backend: blobStoreFile, DocumentPath: t.TempDir()}, Notify: notifySettings{Sender: sender}}
		cfg.DB.URL, cfg.DB.Migrate, cfg.Auth.Mode, cfg.Auth.DevToken, cfg.Auth.DevUserID = dsn, migrateVerify, "dev", token, userID
		cfg.Auth.DevUserEmail, cfg.Auth.DevDisplayName, cfg.Auth.DevUserAdmin = name+"@e2e.test", name, admin
		cfg.DB.MaxConnections, cfg.HTTP.RequestTimeout, cfg.Storage.MaxUploadBytes, cfg.HTTP.ShutdownPeriod = 4, 10*time.Second, 1<<20, time.Second
		app, err := newApplication(ctx, cfg, quiet)
		if err != nil {
			t.Fatalf("start server: %v", err)
		}
		srv := httptest.NewServer(app.handler)
		t.Cleanup(func() { srv.Close(); app.close() })
		return app, srv
	}
	adminApp, admin := start(adminToken, base, "notify-admin", true, notifySenderWorker)
	_, writer := start(writerToken, base+1, "notify-writer", false, notifySenderServe)
	writerID := strconv.FormatInt(base+1, 10)
	e := &e2e{t: t}
	ok := func(r reply, what string) map[string]any {
		if r.status != http.StatusOK {
			t.Fatalf("%s: HTTP %d %v", what, r.status, r.body)
		}
		return r.body
	}
	ok(e.call(writer, writerToken, "GET", "/api/me", nil), "the assignee signs in once")
	caseID := str(ok(e.call(admin, adminToken, "POST", "/api/cases", map[string]any{"caseTypeCode": "OPC_DEMANDE_PC", "title": "Courriel laissé au notifier"}), "a case"), "case", "subjectRef", "id")
	ok(e.call(admin, adminToken, "POST", "/api/cases/"+caseID+"/tasks", map[string]any{
		"taskTypeCode": "DOCUMENT_CHECK", "title": "Contrôler", "assigneeUserId": writerID}), "a task for the writer")

	stopped := make(chan struct{})
	go func() { adminApp.notifier.Run(ctx); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the server runs no sender when goeland-server notify mails")
	}
	adminApp.outbox.Drain(ctx)
	var status string
	if err := adminApp.pool.QueryRow(ctx, `SELECT email_status FROM notification WHERE case_id = $1 AND recipient_id = $2`, caseID, writerID).Scan(&status); err != nil {
		t.Fatalf("the writer's notification: %v", err)
	}
	if status != string(notification.EmailPending) {
		t.Fatalf("the server marks the mail for goeland-server notify, without a relay: %s", status)
	}
	rec := httptest.NewRecorder()
	adminApp.metrics.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, want := range []string{`goeland_notification_mails{state="pending"}`, "goeland_notification_mail_oldest_due_age_seconds", `goeland_backlog_scrape_error{backlog="notification"} 0`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("the metrics show the mail queue: no %s", want)
		}
	}
}

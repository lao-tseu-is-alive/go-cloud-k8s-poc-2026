package integration

import (
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/task"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/timeline"
)

// mailedUser records an employee with an e-mail address.
func mailedUser(t *testing.T, env *testEnv, name string) *core.AppUser {
	t.Helper()
	u, err := env.coreRepo.RecordUser(env.ctx, core.UserProfile{UserID: "it-" + uniqueToken(), DisplayName: name, Email: "sub-" + uniqueToken() + "@example.org"})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// subscriptionRow is how a person was notified of a case.
type subscriptionRow struct {
	category notification.Category
	digest   bool
	due      time.Time
}

// rowsOf lists the notifications of a person on a case.
func rowsOf(t *testing.T, env *testEnv, caseID uuid.UUID, userID string) []subscriptionRow {
	t.Helper()
	rows, err := env.pool.Query(env.ctx, `SELECT category, digest, next_attempt_at FROM notification WHERE case_id = $1 AND recipient_id = $2 ORDER BY created_at`, caseID, userID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []subscriptionRow
	for rows.Next() {
		var r subscriptionRow
		if err := rows.Scan(&r.category, &r.digest, &r.due); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// TestNotificationSubscriptions covers GLD-111: a case or a type followed for
// oneself, the events chosen, the READ right and the entry's visibility, the
// role's immediate notification winning, an earlier event never told, the
// digest due at the end of the period and mailed once, the period changed,
// the unsubscription.
func TestNotificationSubscriptions(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := notification.NewService(env.pool, log)
	if err != nil {
		t.Fatal(err)
	}
	c := notifier(t, env, true)
	follower, watcher := mailedUser(t, env, "Fanny Suiveuse"), mailedUser(t, env, "Victor Veilleur")
	cs := openCase(t, env, "Affaire suivie "+uniqueToken())

	sub, err := svc.Subscribe(ctx, follower.UserID, notification.SubscriptionInput{CaseID: &cs.ID})
	if err != nil || len(sub.Events) != 3 || sub.CaseTitle != cs.Title || sub.CaseTypeCode != "" {
		t.Fatalf("a case subscription takes the default events: %+v (%v)", sub, err)
	}
	if _, err := svc.Subscribe(ctx, follower.UserID, notification.SubscriptionInput{CaseID: &cs.ID, Events: []notification.SubscriptionEvent{notification.EventCaseOpened}}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a case subscription does not follow new cases: %v", err)
	}
	secret, _, err := env.caseSvc.Create(ctx, caseInput("Abonnement confidentiel "+uniqueToken(), rights.ConfidentialLevel))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Subscribe(ctx, follower.UserID, notification.SubscriptionInput{CaseID: &secret.ID}); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("a case one may not read cannot be followed: %v", err)
	}
	typeSub, err := svc.Subscribe(ctx, watcher.UserID, notification.SubscriptionInput{CaseTypeCode: "OPC_DEMANDE_PC"})
	if err != nil || len(typeSub.Events) != 1 || typeSub.Events[0] != notification.EventCaseOpened || typeSub.CaseTypeLabel == "" {
		t.Fatalf("a type subscription follows new cases only by default: %+v (%v)", typeSub, err)
	}

	assertEntriesFollowed(t, env, c, cs.ID, follower.UserID, watcher.UserID)
	assertRoleWins(t, env, svc, c, cs.ID, follower.UserID)

	opened := openCase(t, env, "Nouvelle affaire du type "+uniqueToken())
	deliver(t, env, c, opened.ID, "CASE_CREATED")
	if got := rowsOf(t, env, opened.ID, watcher.UserID); len(got) != 1 || got[0].category != notification.CategorySubscription {
		t.Fatalf("a new case of the type is notified to its follower: %+v", got)
	}
	late := mailedUser(t, env, "Lucie Tardive")
	if _, err := svc.Subscribe(ctx, late.UserID, notification.SubscriptionInput{CaseTypeCode: "OPC_DEMANDE_PC"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, env, c, opened.ID, "CASE_CREATED")
	if got := rowsOf(t, env, opened.ID, late.UserID); len(got) != 0 {
		t.Fatalf("a subscription never reaches an event before it: %+v", got)
	}

	assertDigestMailed(t, env, svc, follower, cs.ID)
	assertAccessWithdrawn(t, env, svc, c)

	list, digest, err := svc.Subscriptions(ctx, rights.Viewer{UserID: watcher.UserID}, nil)
	if err != nil || len(list) != 1 || digest != notification.DefaultDigest() {
		t.Fatalf("the watcher's subscriptions and default digest: %+v %+v (%v)", list, digest, err)
	}
	if err := svc.Unsubscribe(ctx, follower.UserID, typeSub.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("another person's subscription cannot be ended: %v", err)
	}
	if err := svc.Unsubscribe(ctx, watcher.UserID, typeSub.ID); err != nil {
		t.Fatal(err)
	}
	if list, _, err := svc.Subscriptions(ctx, rights.Viewer{UserID: watcher.UserID}, nil); err != nil || len(list) != 0 {
		t.Fatalf("unsubscribed: %+v (%v)", list, err)
	}
}

// assertEntriesFollowed checks the timeline events: a new entry reaches the
// case's follower in its digest, not the type's follower (new cases only),
// and an internal entry needs CONTRIBUTE.
func assertEntriesFollowed(t *testing.T, env *testEnv, c *notification.Consumer, caseID uuid.UUID, follower, watcher string) {
	t.Helper()
	addEntry(t, env, timeline.CreateInput{CaseID: caseID, Type: timeline.TypeComment, Title: "Suivi", Body: "Un mot"})
	deliver(t, env, c, caseID, "TIMELINE_ENTRY_ADDED")
	got := rowsOf(t, env, caseID, follower)
	if len(got) != 1 || got[0].category != notification.CategorySubscription || !got[0].digest || !got[0].due.After(time.Now()) {
		t.Fatalf("a new entry waits in the follower's digest: %+v", got)
	}
	if got := rowsOf(t, env, caseID, watcher); len(got) != 0 {
		t.Fatalf("the type's follower only hears of new cases: %+v", got)
	}
	addEntry(t, env, timeline.CreateInput{CaseID: caseID, Type: timeline.TypeComment, Title: "Interne", Body: "Entre nous", Visibility: timeline.VisibilityInternal})
	deliver(t, env, c, caseID, "TIMELINE_ENTRY_ADDED")
	if got := rowsOf(t, env, caseID, follower); len(got) != 1 {
		t.Fatalf("an internal entry is not told to a follower holding READ only: %+v", got)
	}
	created, err := env.docSvc.Create(env.ctx, document.CreateInput{
		DocumentTypeCode: "PLAN", Title: "Plan suivi " + uniqueToken(), OperatorID: testOperator, LinkToCaseID: &caseID,
	})
	if err != nil {
		t.Fatal(err)
	}
	// The link is audited on the document, naming the case.
	if err := c.Handle(env.ctx, lastOutboxEvent(t, env, created.Document.ID, "RELATIONSHIP_LINKED")); err != nil {
		t.Fatal(err)
	}
	if got := rowsOf(t, env, caseID, follower); len(got) != 2 || got[1].category != notification.CategorySubscription {
		t.Fatalf("a document added to the case reaches its follower: %+v", got)
	}
}

// assertRoleWins checks that a person both assigned and following the
// task's case is notified once, by role and at once, while another task is
// told to the follower in its digest.
func assertRoleWins(t *testing.T, env *testEnv, svc *notification.Service, c *notification.Consumer, caseID uuid.UUID, follower string) {
	t.Helper()
	events := []notification.SubscriptionEvent{notification.EventEntryAdded, notification.EventTask}
	if _, err := svc.Subscribe(env.ctx, follower, notification.SubscriptionInput{CaseID: &caseID, Events: events}); err != nil {
		t.Fatal(err)
	}
	giveTask(t, env, caseID, task.Assignee{UserID: &follower})
	deliver(t, env, c, caseID, "TASK_CREATED")
	got := rowsOf(t, env, caseID, follower)
	if len(got) != 3 || got[2].category != notification.CategoryTaskMine || got[2].digest {
		t.Fatalf("the assignee is notified once, by role, at once: %+v", got)
	}
	other := newUser(t, env, "Autre assigné")
	giveTask(t, env, caseID, task.Assignee{UserID: &other.UserID})
	deliver(t, env, c, caseID, "TASK_CREATED")
	if got := rowsOf(t, env, caseID, follower); len(got) != 4 || got[3].category != notification.CategorySubscription || !got[3].digest {
		t.Fatalf("another task reaches the follower in its digest: %+v", got)
	}
}

// assertDigestMailed changes the period (the waiting mails move), makes the
// digest due and checks it is mailed once, with every waiting event.
func assertDigestMailed(t *testing.T, env *testEnv, svc *notification.Service, follower *core.AppUser, caseID uuid.UUID) {
	t.Helper()
	ctx := env.ctx
	weekly := notification.Digest{PeriodHours: 168, SendHour: 8}
	if _, err := svc.SetDigest(ctx, follower.UserID, weekly); err != nil {
		t.Fatal(err)
	}
	for _, r := range rowsOf(t, env, caseID, follower.UserID) {
		if r.digest && !r.due.Equal(weekly.Next(time.Now())) {
			t.Fatalf("a new period moves the waiting mails to its end: %+v", r)
		}
	}
	if _, err := svc.SetDigest(ctx, follower.UserID, notification.Digest{PeriodHours: 0, SendHour: 8}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a period below an hour is refused: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `UPDATE notification SET next_attempt_at = now() WHERE recipient_id = $1 AND digest`, follower.UserID); err != nil {
		t.Fatal(err)
	}
	mailer := &recordingMailer{}
	sender, err := notification.NewSender(env.pool, mailer, notification.SenderConfig{PublicURL: "https://goeland.example"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.SendDue(ctx); err != nil {
		t.Fatal(err)
	}
	var digests []notification.Message
	for _, m := range mailer.sent {
		if m.To == follower.Email && strings.Contains(m.Subject, "nouveautés") {
			digests = append(digests, m)
		}
	}
	if len(digests) != 1 || strings.Count(digests[0].Text, "  - ") != 3 || !strings.Contains(digests[0].Text, "/subscriptions") {
		t.Fatalf("one digest with the three waiting events: %+v", digests)
	}
	if got := emailStatuses(t, env, caseID)[follower.UserID]; got != notification.EmailSent {
		t.Fatalf("the digest's notifications are marked sent: %s", got)
	}
}

// assertAccessWithdrawn checks a case that becomes confidential while its
// event waits in a digest: it leaves the follower's list, and the digest is
// not mailed, its row skipped.
func assertAccessWithdrawn(t *testing.T, env *testEnv, svc *notification.Service, c *notification.Consumer) {
	t.Helper()
	ctx := env.ctx
	follower := mailedUser(t, env, "Nina Retirée")
	cs := openCase(t, env, "Affaire bientôt confidentielle "+uniqueToken())
	if _, err := svc.Subscribe(ctx, follower.UserID, notification.SubscriptionInput{CaseID: &cs.ID}); err != nil {
		t.Fatal(err)
	}
	addEntry(t, env, timeline.CreateInput{CaseID: cs.ID, Type: timeline.TypeComment, Title: "Suivi", Body: "Un mot"})
	deliver(t, env, c, cs.ID, "TIMELINE_ENTRY_ADDED")
	if got := rowsOf(t, env, cs.ID, follower.UserID); len(got) != 1 || !got[0].digest {
		t.Fatalf("the entry waits in the digest: %+v", got)
	}
	if _, err := env.pool.Exec(ctx, `UPDATE record_metadata SET confidentiality_level = $2 WHERE subject_id = $1`, cs.ID, rights.ConfidentialLevel); err != nil {
		t.Fatal(err)
	}
	if list, _, err := svc.Subscriptions(ctx, rights.Viewer{UserID: follower.UserID}, nil); err != nil || len(list) != 0 {
		t.Fatalf("a case no longer readable leaves the list: %+v (%v)", list, err)
	}
	if _, err := env.pool.Exec(ctx, `UPDATE notification SET next_attempt_at = now() WHERE recipient_id = $1 AND digest`, follower.UserID); err != nil {
		t.Fatal(err)
	}
	mailer := &recordingMailer{}
	sender, err := notification.NewSender(env.pool, mailer, notification.SenderConfig{PublicURL: "https://goeland.example"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.SendDue(ctx); err != nil {
		t.Fatal(err)
	}
	for _, m := range mailer.sent {
		if m.To == follower.Email {
			t.Fatalf("no digest names a case no longer readable: %+v", m)
		}
	}
	if got := emailStatuses(t, env, cs.ID)[follower.UserID]; got != notification.EmailSkipped {
		t.Fatalf("its row is skipped: %s", got)
	}
}

package integration

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/outbox"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/portal"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/task"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/timeline"
)

// notifier builds the notifications consumer, mailing or not.
func notifier(t *testing.T, env *testEnv, mail bool) *notification.Consumer {
	t.Helper()
	c, err := notification.NewConsumer(env.pool, notification.ConsumerConfig{MailEnabled: mail}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// lastOutboxEvent is the newest outbox event of the case with this type.
func lastOutboxEvent(t *testing.T, env *testEnv, caseID uuid.UUID, eventType string) *outbox.Event {
	t.Helper()
	rows, err := env.pool.Query(env.ctx, `
SELECT id, subject_kind, subject_id, event_type, audit_event_id, payload, occurred_at, correlation_id, request_id, attempts
FROM outbox_event WHERE subject_id = $1 AND event_type = $2 ORDER BY occurred_at DESC, id DESC LIMIT 1`, caseID, eventType)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[outbox.Event])
	if err != nil {
		t.Fatalf("outbox event %s of %s: %v", eventType, caseID, err)
	}
	return ev
}

// deliverAll hands every outbox event of the case with this type to the consumer.
func deliverAll(t *testing.T, env *testEnv, c *notification.Consumer, caseID uuid.UUID, eventType string) {
	t.Helper()
	rows, err := env.pool.Query(env.ctx, `
SELECT id, subject_kind, subject_id, event_type, audit_event_id, payload, occurred_at, correlation_id, request_id, attempts
FROM outbox_event WHERE subject_id = $1 AND event_type = $2`, caseID, eventType)
	if err != nil {
		t.Fatal(err)
	}
	events, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[outbox.Event])
	if err != nil || len(events) == 0 {
		t.Fatalf("outbox events %s of %s: %d (%v)", eventType, caseID, len(events), err)
	}
	for _, ev := range events {
		if err := c.Handle(env.ctx, ev); err != nil {
			t.Fatalf("handle %s: %v", eventType, err)
		}
	}
}

// deliver hands the case's newest event of this type to the consumer twice,
// as an at-least-once outbox may.
func deliver(t *testing.T, env *testEnv, c *notification.Consumer, caseID uuid.UUID, eventType string) {
	t.Helper()
	ev := lastOutboxEvent(t, env, caseID, eventType)
	for range 2 {
		if err := c.Handle(env.ctx, ev); err != nil {
			t.Fatalf("handle %s: %v", eventType, err)
		}
	}
}

// notified lists who was notified of the case, with the category.
func notified(t *testing.T, env *testEnv, caseID uuid.UUID) map[string]notification.Category {
	t.Helper()
	rows, err := env.pool.Query(env.ctx, `SELECT recipient_id, category FROM notification WHERE case_id = $1`, caseID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]notification.Category{}
	var count int
	for rows.Next() {
		var id string
		var c notification.Category
		if err := rows.Scan(&id, &c); err != nil {
			t.Fatal(err)
		}
		out[id] = c
		count++
	}
	if count != len(out) {
		t.Fatalf("one notification per recipient and event: %d rows for %d people", count, len(out))
	}
	return out
}

// giveTask creates an open task of the case for the assignee.
func giveTask(t *testing.T, env *testEnv, caseID uuid.UUID, to task.Assignee) {
	t.Helper()
	if _, _, err := env.taskSvc.Create(env.ctx, task.CreateInput{CaseID: caseID, Content: task.Content{TypeCode: "OTHER", Title: "À traiter"}, Assignee: to, OperatorID: testOperator}); err != nil {
		t.Fatal(err)
	}
}

// unitWith is a unit with members, and dispatchers among them.
func unitWith(t *testing.T, env *testEnv, members, dispatchers int) (uuid.UUID, []string) {
	t.Helper()
	unit := newUnit(t, env, "SERVICE", "Service notifié "+uniqueToken(), nil)
	var ids []string
	for i := range members {
		u := newUser(t, env, "Membre notifié")
		member(t, env, u, unit.ID, "USER_MEMBER_OF_ORG_UNIT")
		if i < dispatchers {
			member(t, env, u, unit.ID, "USER_DISPATCHES_ORG_UNIT")
		}
		ids = append(ids, u.UserID)
	}
	return unit.ID, ids
}

// TestNotificationsOfTasks covers GLD-102 for the tasks: the assignee, a
// unit's dispatchers, the members of a small unit without one, nobody in a
// large unit without one; never the operator, never someone who may not read
// the case, never an old event, once per redelivery.
func TestNotificationsOfTasks(t *testing.T) {
	env := newTestEnv(t)
	c := notifier(t, env, false)

	alice := newUser(t, env, "Alice Notifiée")
	toAlice := openCase(t, env, "Notification personnelle "+uniqueToken())
	giveTask(t, env, toAlice.ID, task.Assignee{UserID: &alice.UserID})
	deliver(t, env, c, toAlice.ID, "TASK_CREATED")
	if got := notified(t, env, toAlice.ID); len(got) != 1 || got[alice.UserID] != notification.CategoryTaskMine {
		t.Fatalf("the assignee is notified once: %v", got)
	}

	self := openCase(t, env, "Notification à soi "+uniqueToken())
	grant(t, env, self.ID, rights.GranteeUser, alice.UserID, rights.LevelManage)
	if _, _, err := env.taskSvc.Create(env.ctx, task.CreateInput{CaseID: self.ID, Content: task.Content{TypeCode: "OTHER", Title: "Pour moi"},
		Assignee: task.Assignee{UserID: &alice.UserID}, OperatorID: alice.UserID}); err != nil {
		t.Fatal(err)
	}
	deliver(t, env, c, self.ID, "TASK_CREATED")
	if got := notified(t, env, self.ID); len(got) != 0 {
		t.Fatalf("the operator is not notified of its own change: %v", got)
	}

	dispatched, people := unitWith(t, env, 5, 1)
	toUnit := openCase(t, env, "Notification d'unité "+uniqueToken())
	giveTask(t, env, toUnit.ID, task.Assignee{OrgUnitID: &dispatched})
	deliver(t, env, c, toUnit.ID, "TASK_CREATED")
	if got := notified(t, env, toUnit.ID); len(got) != 1 || got[people[0]] != notification.CategoryTaskUnit {
		t.Fatalf("only the unit's dispatcher is notified: %v", got)
	}

	small, few := unitWith(t, env, 2, 0)
	toSmall := openCase(t, env, "Notification petite unité "+uniqueToken())
	giveTask(t, env, toSmall.ID, task.Assignee{OrgUnitID: &small})
	deliver(t, env, c, toSmall.ID, "TASK_CREATED")
	if got := notified(t, env, toSmall.ID); len(got) != 2 || got[few[0]] != notification.CategoryTaskUnit || got[few[1]] != notification.CategoryTaskUnit {
		t.Fatalf("the members of a small unit without dispatcher are notified: %v", got)
	}

	large, _ := unitWith(t, env, 4, 0)
	toLarge := openCase(t, env, "Notification grande unité "+uniqueToken())
	giveTask(t, env, toLarge.ID, task.Assignee{OrgUnitID: &large})
	deliver(t, env, c, toLarge.ID, "TASK_CREATED")
	if got := notified(t, env, toLarge.ID); len(got) != 0 {
		t.Fatalf("a large unit without dispatcher notifies nobody: %v", got)
	}

	secret, _, err := env.caseSvc.Create(env.ctx, caseInput("Notification confidentielle "+uniqueToken(), rights.ConfidentialLevel))
	if err != nil {
		t.Fatal(err)
	}
	giveTask(t, env, secret.ID, task.Assignee{OrgUnitID: &small})
	deliver(t, env, c, secret.ID, "TASK_CREATED")
	if got := notified(t, env, secret.ID); len(got) != 0 {
		t.Fatalf("nobody who may not read the case is notified: %v", got)
	}

	late := openCase(t, env, "Notification tardive "+uniqueToken())
	giveTask(t, env, late.ID, task.Assignee{UserID: &alice.UserID})
	old := lastOutboxEvent(t, env, late.ID, "TASK_CREATED")
	old.OccurredAt = time.Now().Add(-2 * notification.DefaultMaxAge)
	if err := c.Handle(env.ctx, old); err != nil {
		t.Fatal(err)
	}
	if got := notified(t, env, late.ID); len(got) != 0 {
		t.Fatalf("an old event is not notified: %v", got)
	}
}

// TestNotificationsOfCitizens covers GLD-102 on the portal: a share and the
// filing acknowledgement notify the citizen, the citizen's answer the
// assignees of the case's open tasks, the filing's triage task the unit's
// dispatcher.
func TestNotificationsOfCitizens(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	c := notifier(t, env, false)
	f := newPortalFixture(t, env)
	citizen, err := f.svc.Citizen(ctx, citizenToken(t, f.external, rights.ScopePortal))
	if err != nil {
		t.Fatal(err)
	}
	me := notification.CitizenRecipient(f.actorID)

	request := validatedEntry(t, env, f.request.ID, timeline.TypeRequest, "Merci de fournir le plan.", timeline.VisibilityCaseParticipants)
	if _, _, err := f.svc.Share(ctx, portal.ShareInput{CaseID: f.request.ID, EntryID: &request.ID, OperatorID: testOperator}); err != nil {
		t.Fatal(err)
	}
	deliver(t, env, c, f.request.ID, "SHARED_WITH_REQUESTER")
	if got := notified(t, env, f.request.ID); len(got) != 1 || got[me] != notification.CategoryShare {
		t.Fatalf("the citizen is notified of the share: %v", got)
	}

	bob := newUser(t, env, "Bob Instructeur")
	giveTask(t, env, f.request.ID, task.Assignee{UserID: &bob.UserID})
	if _, err := f.svc.Answer(ctx, citizen, portal.AnswerInput{CaseID: f.request.ID, RequestEntryID: request.ID, Text: "Voici le plan."}); err != nil {
		t.Fatal(err)
	}
	deliver(t, env, c, f.request.ID, "TIMELINE_ENTRY_ADDED")
	if got := notified(t, env, f.request.ID); got[bob.UserID] != notification.CategoryCitizenAnswer || got[me] != notification.CategoryShare || len(got) != 2 {
		t.Fatalf("the assignee learns of the citizen's answer, the citizen not of its own: %v", got)
	}

	unit, people := unitWith(t, env, 2, 1)
	code := portalCaseType(t, env, unit)
	detail, err := f.svc.File(ctx, citizen, portal.FilingInput{CaseTypeCode: code, Title: "Banc cassé", Text: "Au parc."})
	if err != nil {
		t.Fatal(err)
	}
	filed := detail.Request.CaseID
	deliverAll(t, env, c, filed, "TIMELINE_ENTRY_ADDED")
	deliverAll(t, env, c, filed, "TASK_CREATED")
	if got := notified(t, env, filed); len(got) != 2 || got[me] != notification.CategoryFiled || got[people[0]] != notification.CategoryTaskUnit {
		t.Fatalf("the filing acknowledges the citizen and reaches the unit's dispatcher: %v", got)
	}
	assertCitizenList(t, env, f.request.ID, filed, me)
}

// assertCitizenList checks a citizen's own list: its two notices, then only
// the one of the request it is still the requester of.
func assertCitizenList(t *testing.T, env *testEnv, shared, filed uuid.UUID, me string) {
	t.Helper()
	svc, err := notification.NewService(env.pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	reader := notification.Reader{RecipientID: me}
	page, err := svc.ListMine(env.ctx, reader, 0, "", false)
	if err != nil || len(page.Notifications) != 2 || page.Unread != 2 {
		t.Fatalf("the citizen lists its share and its acknowledgement: %+v (%v)", page, err)
	}
	var edge uuid.UUID
	if err := env.pool.QueryRow(env.ctx, `
SELECT r.id FROM subject_relationship r JOIN relationship_type rt ON rt.id = r.relationship_type_id
WHERE rt.code = 'CASE_HAS_ACTOR_REQUESTER' AND r.source_subject_id = $1 AND r.deleted_at IS NULL`, shared).Scan(&edge); err != nil {
		t.Fatal(err)
	}
	if _, _, err := env.coreSvc.UnlinkSubjects(env.ctx, edge, testOperator, "mauvais demandeur"); err != nil {
		t.Fatal(err)
	}
	page, err = svc.ListMine(env.ctx, reader, 0, "", false)
	if err != nil || len(page.Notifications) != 1 || page.Notifications[0].CaseID != filed || page.Unread != 1 {
		t.Fatalf("a case taken away from the citizen leaves its list: %+v (%v)", page, err)
	}
}

// recordingMailer keeps the mails it is given, or fails them all.
type recordingMailer struct {
	mu   sync.Mutex
	sent []notification.Message
	fail bool
}

// Send records msg, or fails.
func (m *recordingMailer) Send(_ context.Context, msg notification.Message) error {
	if m.fail {
		return errors.New("relay unavailable")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, msg)
	return nil
}

// TestNotificationSenderAndService covers the mail of GLD-102 (sent with the
// case's stable link, skipped without an address or when turned off, retried
// then given up and shown to administrators) and the employee's side (list,
// unread count, read marks, preferences).
func TestNotificationSenderAndService(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	c := notifier(t, env, true)
	svc, err := notification.NewService(env.pool, log)
	if err != nil {
		t.Fatal(err)
	}

	anna, err := env.coreRepo.RecordUser(ctx, core.UserProfile{UserID: "it-" + uniqueToken(), DisplayName: "Anna Courriel", Email: "anna-" + uniqueToken() + "@example.org"})
	if err != nil {
		t.Fatal(err)
	}
	noMail := newUser(t, env, "Sans Adresse")
	quiet, err := env.coreRepo.RecordUser(ctx, core.UserProfile{UserID: "it-" + uniqueToken(), DisplayName: "Carole Discrète", Email: "carole-" + uniqueToken() + "@example.org"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePreferences(ctx, quiet.UserID, notification.StaffCategories, []notification.Preference{{Category: notification.CategoryTaskMine, Email: false}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePreferences(ctx, quiet.UserID, notification.StaffCategories, []notification.Preference{{Category: notification.CategoryShare}}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("an employee has no citizen category: %v", err)
	}

	cs := openCase(t, env, "Courriel de notification "+uniqueToken())
	for _, who := range []string{anna.UserID, noMail.UserID, quiet.UserID} {
		giveTask(t, env, cs.ID, task.Assignee{UserID: &who})
		deliver(t, env, c, cs.ID, "TASK_CREATED")
	}
	mailer := &recordingMailer{}
	sender, err := notification.NewSender(env.pool, mailer, notification.SenderConfig{PublicURL: "https://goeland.example"}, log)
	if err != nil {
		t.Fatal(err)
	}
	round, err := sender.SendDue(ctx)
	if err != nil || round.Sent < 1 || round.Skipped < 1 || round.Failed != 0 {
		t.Fatalf("the pass counts what it sent and skipped: %+v (%v)", round, err)
	}
	statuses := emailStatuses(t, env, cs.ID)
	if statuses[anna.UserID] != notification.EmailSent || statuses[noMail.UserID] != notification.EmailSkipped || statuses[quiet.UserID] != notification.EmailSkipped {
		t.Fatalf("sent with an address and the category on, skipped otherwise: %v", statuses)
	}
	var toAnna *notification.Message
	for i := range mailer.sent {
		if mailer.sent[i].To == anna.Email {
			toAnna = &mailer.sent[i]
		}
	}
	if toAnna == nil || !strings.Contains(toAnna.Text, "https://goeland.example/cases/ref/") || !strings.Contains(toAnna.Subject, cs.Title) {
		t.Fatalf("the mail carries the title and the stable link: %+v", toAnna)
	}

	assertMailGivenUp(t, env, c, svc, log)

	page, err := svc.ListMine(ctx, notification.Reader{RecipientID: anna.UserID, Viewer: new(viewerOf(t, env, anna.UserID))}, 0, "", true)
	if err != nil || len(page.Notifications) != 1 || page.Unread != 1 || page.Notifications[0].CaseTitle != cs.Title || page.Notifications[0].EventType != "TASK_CREATED" {
		t.Fatalf("the person lists its unread notification: %+v (%v)", page, err)
	}
	reader := notification.Reader{RecipientID: anna.UserID, Viewer: new(viewerOf(t, env, anna.UserID))}
	if unread, err := svc.MarkRead(ctx, notification.Reader{RecipientID: noMail.UserID, Viewer: new(viewerOf(t, env, noMail.UserID))}, []uuid.UUID{page.Notifications[0].ID}, false); err != nil || unread != 1 {
		t.Fatalf("another person's mark changes nothing of its own: %d (%v)", unread, err)
	}
	if unread, err := svc.MarkRead(ctx, reader, nil, true); err != nil || unread != 0 {
		t.Fatalf("mark all read: %d (%v)", unread, err)
	}
	prefs, err := svc.Preferences(ctx, quiet.UserID, notification.StaffCategories)
	if err != nil || len(prefs) != len(notification.StaffCategories) || prefs[0].Email || !prefs[1].Email {
		t.Fatalf("the recorded choice and the defaults: %+v (%v)", prefs, err)
	}
}

// assertMailGivenUp fails a mail until its last attempt and finds it in the
// administrators' list.
func assertMailGivenUp(t *testing.T, env *testEnv, c *notification.Consumer, svc *notification.Service, log *slog.Logger) {
	t.Helper()
	ctx := env.ctx
	ben, err := env.coreRepo.RecordUser(ctx, core.UserProfile{UserID: "it-" + uniqueToken(), DisplayName: "Ben Injoignable", Email: "ben-" + uniqueToken() + "@example.org"})
	if err != nil {
		t.Fatal(err)
	}
	cs := openCase(t, env, "Courriel en échec "+uniqueToken())
	giveTask(t, env, cs.ID, task.Assignee{UserID: &ben.UserID})
	deliver(t, env, c, cs.ID, "TASK_CREATED")
	failing, err := notification.NewSender(env.pool, &recordingMailer{fail: true}, notification.SenderConfig{PublicURL: "https://goeland.example"}, log)
	if err != nil {
		t.Fatal(err)
	}
	if round, err := failing.RunOnce(ctx); err != nil || round.Failed < 1 || round.Sent != 0 {
		t.Fatalf("a pass counts the refused mails: %+v (%v)", round, err)
	}
	if got := emailStatuses(t, env, cs.ID)[ben.UserID]; got != notification.EmailPending {
		t.Fatalf("a failed mail is retried later: %s", got)
	}
	if _, err := env.pool.Exec(ctx, `UPDATE notification SET attempts = $2 - 1, next_attempt_at = now() - interval '10 minutes' WHERE case_id = $1`, cs.ID, notification.MaxAttempts); err != nil {
		t.Fatal(err)
	}
	backlog, err := svc.Backlog(ctx)
	if err != nil || backlog.Pending < 1 || backlog.OldestDueAt == nil || time.Since(*backlog.OldestDueAt) < 10*time.Minute {
		t.Fatalf("the backlog shows a mail due for ten minutes, as when no sender runs: %+v (%v)", backlog, err)
	}
	if _, err := failing.SendDue(ctx); err != nil {
		t.Fatal(err)
	}
	if got := emailStatuses(t, env, cs.ID)[ben.UserID]; got != notification.EmailFailed {
		t.Fatalf("the last attempt gives the mail up: %s", got)
	}
	if backlog, err := svc.Backlog(ctx); err != nil || backlog.Failed < 1 {
		t.Fatalf("the backlog counts the given-up mail: %+v (%v)", backlog, err)
	}
	failed, _, err := svc.ListFailed(ctx, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range failed {
		if n.CaseID == cs.ID && n.RecipientID == ben.UserID && n.LastError == "relay unavailable" && n.Attempts == notification.MaxAttempts {
			return
		}
	}
	t.Fatalf("the administrators see the failed mail: %+v", failed)
}

// emailStatuses maps the recipients of the case's notifications to their mail status.
func emailStatuses(t *testing.T, env *testEnv, caseID uuid.UUID) map[string]notification.EmailStatus {
	t.Helper()
	rows, err := env.pool.Query(env.ctx, `SELECT recipient_id, email_status FROM notification WHERE case_id = $1`, caseID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]notification.EmailStatus{}
	for rows.Next() {
		var id string
		var s notification.EmailStatus
		if err := rows.Scan(&id, &s); err != nil {
			t.Fatal(err)
		}
		out[id] = s
	}
	return out
}

// TestNotificationMailsTheCurrentAddress checks that a citizen is mailed at
// its current e-mail contact, never at one it replaced (ended, kept as
// history), even when the ended one was primary and older.
func TestNotificationMailsTheCurrentAddress(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	c := notifier(t, env, true)
	f := newPortalFixture(t, env)
	old, current := "ancienne-"+uniqueToken()+"@example.org", "nouvelle-"+uniqueToken()+"@example.org"
	if _, err := env.pool.Exec(ctx, `
INSERT INTO actor_contact (actor_id, contact_type, value, is_primary, created_at, ended_at, ended_by)
VALUES ($1, 6, $2, true, now() - interval '1 day', now(), $4), ($1, 6, $3, true, now(), NULL, '')`,
		f.actorID, old, current, testOperator); err != nil {
		t.Fatal(err)
	}
	request := validatedEntry(t, env, f.request.ID, timeline.TypeRequest, "Merci de fournir le plan.", timeline.VisibilityCaseParticipants)
	if _, _, err := f.svc.Share(ctx, portal.ShareInput{CaseID: f.request.ID, EntryID: &request.ID, OperatorID: testOperator}); err != nil {
		t.Fatal(err)
	}
	deliver(t, env, c, f.request.ID, "SHARED_WITH_REQUESTER")
	mailer := &recordingMailer{}
	sender, err := notification.NewSender(env.pool, mailer, notification.SenderConfig{PublicURL: "https://goeland.example"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.SendDue(ctx); err != nil {
		t.Fatal(err)
	}
	for _, m := range mailer.sent {
		if strings.Contains(m.To, old) {
			t.Fatalf("mailed to the replaced address: %s", m.To)
		}
		if strings.Contains(m.To, current) {
			return
		}
	}
	t.Fatalf("the citizen is mailed at its current address: %+v", mailer.sent)
}

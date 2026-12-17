package integration

import (
	"testing"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// subjectAccessLog lists the access log of one subject, newest first, as seen by viewer.
func subjectAccessLog(t *testing.T, env *testEnv, subject uuid.UUID, viewer rights.Viewer) []*rights.AccessAuditEvent {
	t.Helper()
	res, err := env.coreSvc.ListAccessAudit(env.ctx, rights.AccessAuditFilter{Viewer: viewer, SubjectID: &subject, Limit: sqlkit.MaxPageSize})
	if err != nil {
		t.Fatalf("list accesses: %v", err)
	}
	return res.Events
}

// TestReadsAreLogged covers the access log (GLD-033, GLD-089): a read of any
// subject is recorded, granted or denied, once per window when repeated, and
// the log hides labels from those who cannot read them.
func TestReadsAreLogged(t *testing.T) {
	env := newTestEnv(t)
	x := newUser(t, env, "Xavier Lecture")
	secret, _, err := env.caseSvc.Create(env.ctx, caseInput("Dossier secret "+uniqueToken(), 3))
	if err != nil {
		t.Fatalf("create confidential case: %v", err)
	}
	public := openCase(t, env, "Dossier public "+uniqueToken())

	for range 2 {
		if _, err := rights.AuditedAccessTx(env.ctx, env.pool, testOperator, public.ID, rights.LevelRead, rights.AccessRead); err != nil {
			t.Fatalf("read the public case: %v", err)
		}
	}
	if _, err := rights.AuditedAccessTx(env.ctx, env.pool, x.UserID, public.ID, rights.LevelRead, rights.AccessRead); err != nil {
		t.Fatalf("another user reads the public case: %v", err)
	}
	if got := subjectAccessLog(t, env, public.ID, viewerOf(t, env, x.UserID)); len(got) != 2 || got[1].ConfidentialityLevel >= rights.ConfidentialLevel || got[1].Action != rights.AccessRead {
		t.Fatalf("a public read is logged, once per user within the window: %d rows", len(got))
	}

	if _, err := rights.AuditedAccessTx(env.ctx, env.pool, testOperator, secret.ID, rights.LevelRead, rights.AccessRead); err != nil {
		t.Fatalf("the creator reads its confidential case: %v", err)
	}
	_, err = rights.AuditedAccessTx(env.ctx, env.pool, x.UserID, secret.ID, rights.LevelRead, rights.AccessRead)
	denied(t, "reading a confidential case without a grant", err)

	events := subjectAccessLog(t, env, secret.ID, viewerOf(t, env, testOperator))
	if len(events) != 2 {
		t.Fatalf("one granted and one denied read: %d rows", len(events))
	}
	refused, allowed := events[0], events[1] // newest first
	if refused.UserID != x.UserID || refused.Outcome != rights.AccessDenied || refused.AccessLevel != rights.LevelNone {
		t.Fatalf("the refusal is recorded: %+v", refused)
	}
	if allowed.UserID != testOperator || allowed.Outcome != rights.AccessGranted || allowed.Action != rights.AccessRead ||
		allowed.AccessSource != rights.SourcePersonal || allowed.ConfidentialityLevel != 3 || allowed.SubjectKind != string(core.SubjectKindCase) {
		t.Fatalf("the granted read is recorded: %+v", allowed)
	}
	if allowed.SubjectLabel != secret.Title {
		t.Fatalf("a reader of the subject sees its label: %q", allowed.SubjectLabel)
	}
	if hidden := subjectAccessLog(t, env, secret.ID, viewerOf(t, env, x.UserID)); hidden[0].SubjectLabel != "" {
		t.Fatalf("the log never discloses the label of an unreadable subject: %q", hidden[0].SubjectLabel)
	}

	byUser, err := env.coreSvc.ListAccessAudit(env.ctx, rights.AccessAuditFilter{UserID: x.UserID, Outcome: rights.AccessDenied})
	if err != nil || len(byUser.Events) != 1 || byUser.Events[0].SubjectID != secret.ID {
		t.Fatalf("the log filters by reader and outcome: %+v (%v)", byUser.Events, err)
	}
	if _, err := env.coreSvc.ListAccessAudit(env.ctx, rights.AccessAuditFilter{OrderBy: "user_id"}); err == nil {
		t.Fatal("an unknown sort field is refused")
	}
}

// TestConfidentialDownloadsAreAudited covers DOWNLOAD (GLD-033): the version
// served is recorded, and a refused download is recorded too.
func TestConfidentialDownloadsAreAudited(t *testing.T) {
	env := newTestEnv(t)
	x := newUser(t, env, "Xavier Téléchargement")
	blob := ingest(t, env, "bytes "+uniqueToken()).Blob
	created, err := env.docSvc.Create(env.ctx, document.CreateInput{
		DocumentTypeCode: "PLAN", Title: "Plan confidentiel " + uniqueToken(), ContentBlobID: &blob.ID, OperatorID: testOperator,
		Governance: core.CreateSubjectInput{ConfidentialityLevel: rights.ConfidentialLevel},
	})
	if err != nil {
		t.Fatalf("create confidential document: %v", err)
	}
	doc := created.Document

	if _, err := env.docSvc.Content(env.ctx, testOperator, doc.ID, nil); err != nil {
		t.Fatalf("the creator downloads: %v", err)
	}
	_, err = env.docSvc.Content(env.ctx, x.UserID, doc.ID, nil)
	denied(t, "downloading without READ", err)

	events := subjectAccessLog(t, env, doc.ID, viewerOf(t, env, testOperator))
	if len(events) != 2 {
		t.Fatalf("one granted and one denied download: %d rows", len(events))
	}
	refused, allowed := events[0], events[1]
	if refused.Action != rights.AccessDownload || refused.Outcome != rights.AccessDenied || refused.DocumentVersionID != nil {
		t.Fatalf("the refused download is recorded without a version: %+v", refused)
	}
	if allowed.Action != rights.AccessDownload || allowed.Outcome != rights.AccessGranted ||
		allowed.DocumentVersionID == nil || *allowed.DocumentVersionID != *doc.CurrentVersionID {
		t.Fatalf("the granted download names the version served: %+v", allowed)
	}
}

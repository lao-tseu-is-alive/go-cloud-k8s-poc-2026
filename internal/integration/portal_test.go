package integration

import (
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/actor"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/casefile"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/portal"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/timeline"
)

// portalFixture is a citizen with a request (and a case it is not the requester of).
type portalFixture struct {
	svc      *portal.Service
	citizen  *portal.Citizen
	actorID  uuid.UUID
	external string
	request  *casefile.Case
	other    *casefile.Case
}

// newPortalFixture builds the portal service, a citizen with an account, its
// request and another case.
func newPortalFixture(t *testing.T, env *testEnv) *portalFixture {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo, err := portal.NewPostgresRepository(env.pool, log)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := portal.NewService(repo, log, portal.Options{FilingsPerDay: 2})
	if err != nil {
		t.Fatal(err)
	}
	person, _, err := env.actorSvc.Create(env.ctx, actor.CreateInput{ActorKind: actor.KindPerson, FirstName: "Sofia", LastName: "Citoyenne " + uniqueToken(), OperatorID: testOperator})
	if err != nil {
		t.Fatalf("create the citizen: %v", err)
	}
	f := &portalFixture{svc: svc, actorID: person.ID, external: strconv.FormatInt(900_000_000+rand.Int64N(99_999_999), 10)}
	f.request = openCase(t, env, "Demande portail "+uniqueToken())
	f.other = openCase(t, env, "Autre affaire "+uniqueToken())
	if _, _, err := env.coreSvc.LinkSubjects(env.ctx, core.LinkInput{
		SourceSubjectID: f.request.ID, TargetSubjectID: person.ID, RelationshipTypeCode: "CASE_HAS_ACTOR_REQUESTER", OperatorID: testOperator,
	}); err != nil {
		t.Fatalf("link the requester: %v", err)
	}
	if _, _, err := svc.CreateAccount(env.ctx, person.ID, f.external, testOperator); err != nil {
		t.Fatalf("create the portal account: %v", err)
	}
	if _, _, err := svc.CreateAccount(env.ctx, person.ID, f.external+"0", testOperator); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("one active account per actor: %v", err)
	}
	return f
}

// citizenToken is the authenticated user of a citizen's token with external id.
func citizenToken(t *testing.T, external string, scopes ...string) *authadapter.AuthenticatedUser {
	t.Helper()
	id, err := strconv.ParseInt(external, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return &authadapter.AuthenticatedUser{AppUserID: id, Scopes: scopes}
}

// TestPortalCitizenView covers GLD-086: a citizen sees its own requests and
// only what was shared with it, answers a shared request for more
// information, and never reaches an internal note, another case or the
// employees' world.
func TestPortalCitizenView(t *testing.T) {
	env := newTestEnv(t)
	f := newPortalFixture(t, env)
	ctx := env.ctx

	if _, err := f.svc.Citizen(ctx, citizenToken(t, f.external, rights.ScopeRead, rights.ScopeWrite, rights.ScopeAdmin)); !errors.Is(err, apperr.ErrPermissionDenied) {
		t.Fatalf("an employee's token is not a citizen's: %v", err)
	}
	if _, err := f.svc.Citizen(ctx, citizenToken(t, "8"+f.external, rights.ScopePortal)); !errors.Is(err, apperr.ErrPermissionDenied) {
		t.Fatalf("a citizen without an account is refused: %v", err)
	}
	c, err := f.svc.Citizen(ctx, citizenToken(t, f.external, rights.ScopePortal))
	if err != nil || c.ActorID != f.actorID || c.OperatorID() != "portal:"+f.actorID.String() {
		t.Fatalf("the citizen: %+v (%v)", c, err)
	}
	f.citizen = c

	requests, err := f.svc.ListRequests(ctx, c)
	if err != nil || len(requests) != 1 || requests[0].CaseID != f.request.ID || requests[0].BusinessRef == "" {
		t.Fatalf("the citizen's requests are its own: %+v (%v)", requests, err)
	}
	if _, err := f.svc.RequestDetail(ctx, c, f.other.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("another case is not found: %v", err)
	}
	request, versionID := assertSharing(t, env, f)
	assertAnswer(t, env, f, request, versionID)
	assertClosedAndDisabled(t, env, f, request)
}

// assertSharing shares a request for more information and a document, and
// checks that nothing else (internal note, draft, unshared document, status
// reason) reaches the citizen; it returns the request entry and the shared version.
func assertSharing(t *testing.T, env *testEnv, f *portalFixture) (*timeline.Entry, uuid.UUID) {
	t.Helper()
	ctx, caseID := env.ctx, f.request.ID
	internal := validatedEntry(t, env, caseID, timeline.TypeComment, "Note interne secrète", timeline.VisibilityInternal)
	request := validatedEntry(t, env, caseID, timeline.TypeRequest, "Merci de fournir le plan de situation.", timeline.VisibilityCaseParticipants)
	draft, _, err := env.timelineSvc.Create(ctx, timeline.CreateInput{CaseID: caseID, Type: timeline.TypeComment, Body: "brouillon", OperatorID: testOperator})
	if err != nil {
		t.Fatal(err)
	}
	shared, sharedVersion := titledCaseDocument(t, env, caseID, "Accusé de réception")
	_, unsharedVersion := titledCaseDocument(t, env, caseID, "Rapport interne")

	share := func(entry *uuid.UUID, version *uuid.UUID, operator string) error {
		_, _, err := f.svc.Share(ctx, portal.ShareInput{CaseID: caseID, EntryID: entry, DocumentVersionID: version, OperatorID: operator})
		return err
	}
	for name, id := range map[string]uuid.UUID{"an internal note": internal.ID, "a draft": draft.ID} {
		if err := share(&id, nil, testOperator); !errors.Is(err, apperr.ErrInvalidInput) {
			t.Fatalf("%s is never shared: %v", name, err)
		}
	}
	if _, _, err := env.timelineSvc.Withdraw(ctx, draft.ID, testOperator, "essai"); err != nil {
		t.Fatal(err)
	}
	denied(t, "sharing without CONTRIBUTE", share(&request.ID, nil, "stranger-"+uniqueToken()))
	if err := share(&request.ID, nil, testOperator); err != nil {
		t.Fatalf("share the request: %v", err)
	}
	if err := share(&request.ID, nil, testOperator); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("a share is made once: %v", err)
	}
	if err := share(nil, &sharedVersion, testOperator); err != nil {
		t.Fatalf("share the document: %v", err)
	}
	listed, hasPortal, err := f.svc.ListShares(ctx, caseID)
	if err != nil || !hasPortal || len(listed) != 2 || listed[1].Label != "Accusé de réception" || listed[1].VersionNo == nil || *listed[1].VersionNo != 1 {
		t.Fatalf("the shares are listed with their labels: %v %v", hasPortal, err)
	}
	_, otherVersion := titledCaseDocument(t, env, f.other.ID, "Pièce d'une autre affaire")
	if err := share(nil, &otherVersion, testOperator); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a document of another case is not shared: %v", err)
	}
	if _, _, err := env.caseSvc.Transition(ctx, caseID, casefile.TransitionInput{Target: casefile.StatusSuspended, Reason: "motif interne confidentiel", OperatorID: testOperator}); err != nil {
		t.Fatalf("suspend: %v", err)
	}

	detail, err := f.svc.RequestDetail(ctx, f.citizen, caseID)
	if err != nil {
		t.Fatalf("read the request: %v", err)
	}
	if len(detail.Entries) != 1 || detail.Entries[0].ID != request.ID || len(detail.Documents) != 1 || detail.Documents[0].VersionID != sharedVersion {
		t.Fatalf("only what was shared: %d entries, %d documents", len(detail.Entries), len(detail.Documents))
	}
	if len(detail.Steps) != 2 || detail.Steps[1].Status != int16(casefile.StatusSuspended) || detail.Request.AwaitingAnswer != 1 {
		t.Fatalf("the steps and the request awaiting an answer: %+v / %d", detail.Steps, detail.Request.AwaitingAnswer)
	}
	if dump := strings.ToLower(citizenText(detail)); strings.Contains(dump, "secrète") || strings.Contains(dump, "confidentiel") || strings.Contains(dump, "rapport interne") {
		t.Fatal("nothing internal reaches the citizen")
	}
	assertCitizenAccessLogged(t, env, f.citizen, caseID, "READ")
	if _, err := f.svc.SharedContent(ctx, f.citizen, unsharedVersion); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("an unshared document is not found: %v", err)
	}
	if _, err := f.svc.SharedContent(ctx, f.citizen, sharedVersion); err != nil {
		t.Fatalf("download the shared document: %v", err)
	}
	assertCitizenAccessLogged(t, env, f.citizen, shared.ID, "DOWNLOAD")
	return request, sharedVersion
}

// assertAnswer answers the request with an attachment and checks both sides.
func assertAnswer(t *testing.T, env *testEnv, f *portalFixture, request *timeline.Entry, sharedVersion uuid.UUID) {
	t.Helper()
	ctx, caseID, c := env.ctx, f.request.ID, f.citizen
	if _, err := f.svc.Answer(ctx, c, portal.AnswerInput{CaseID: caseID, RequestEntryID: uuid.New(), Text: "réponse"}); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("only a shared request is answered: %v", err)
	}
	upload, err := env.docSvc.IngestContent(ctx, strings.NewReader("plan "+uniqueToken()), "plan.pdf", "application/pdf", c.OperatorID())
	if err != nil {
		t.Fatal(err)
	}
	detail, err := f.svc.Answer(ctx, c, portal.AnswerInput{
		CaseID: caseID, RequestEntryID: request.ID, Text: "  Voici le plan demandé.  ",
		Attachments: []portal.Attachment{{ContentBlobID: upload.Blob.ID, Title: "Plan de situation"}},
	})
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	if len(detail.Entries) != 2 || len(detail.Documents) != 2 || detail.Request.AwaitingAnswer != 0 || !detail.Entries[0].Answered {
		t.Fatalf("the answer and its document are shared back: %d entries, %d documents, awaiting %d", len(detail.Entries), len(detail.Documents), detail.Request.AwaitingAnswer)
	}
	answer := detail.Entries[1]
	if !answer.FromRequester || answer.AnswersEntryID != request.ID.String() || answer.Body != "Voici le plan demandé." || len(answer.VersionIDs) != 1 {
		t.Fatalf("the answer: %+v", answer)
	}
	sent := detail.Documents[1]
	if !sent.FromRequester || sent.VersionID == sharedVersion || sent.Title != "Plan de situation" {
		t.Fatalf("the citizen's document: %+v", sent)
	}
	// The employees see the answer in the timeline, locked, from the requester.
	entries, err := env.timelineSvc.List(ctx, timeline.ListFilter{CaseID: caseID, ViewerID: testOperator, MaxVisibility: timeline.VisibilityRestricted})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range entries.Entries {
		if e.ID == answer.ID {
			found = e.Status == timeline.StatusLocked && e.Type == timeline.TypeResponse && e.Metadata["origin"] == timeline.OriginRequester && e.CreatedBy == c.OperatorID()
		}
	}
	if !found {
		t.Fatal("the employees see the citizen's answer, locked, from the requester")
	}
	doc, err := env.docSvc.Get(ctx, sent.DocumentID)
	if err != nil || doc.CreatedBy != c.OperatorID() {
		t.Fatalf("the deposited document: %+v (%v)", doc, err)
	}
}

// assertClosedAndDisabled checks that a closed case takes no answer and a
// disabled account no longer signs in.
func assertClosedAndDisabled(t *testing.T, env *testEnv, f *portalFixture, request *timeline.Entry) {
	t.Helper()
	ctx := env.ctx
	if _, _, err := env.caseSvc.Transition(ctx, f.request.ID, casefile.TransitionInput{Target: casefile.StatusClosed, Reason: "traité", OperatorID: testOperator}); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := f.svc.Answer(ctx, f.citizen, portal.AnswerInput{CaseID: f.request.ID, RequestEntryID: request.ID, Text: "encore"}); !errors.Is(err, apperr.ErrInvalidState) {
		t.Fatalf("a closed case takes no answer: %v", err)
	}
	accounts, err := f.svc.ListAccounts(ctx, f.actorID)
	if err != nil || len(accounts) != 1 {
		t.Fatalf("the accounts: %v", err)
	}
	if _, _, err := f.svc.DisableAccount(ctx, accounts[0].ID, testOperator, "départ"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Citizen(ctx, citizenToken(t, f.external, rights.ScopePortal)); !errors.Is(err, apperr.ErrPermissionDenied) {
		t.Fatalf("a disabled account is refused: %v", err)
	}
}

// validatedEntry writes and validates an entry.
func validatedEntry(t *testing.T, env *testEnv, caseID uuid.UUID, kind timeline.EntryType, body string, v timeline.Visibility) *timeline.Entry {
	t.Helper()
	e, _, err := env.timelineSvc.Create(env.ctx, timeline.CreateInput{CaseID: caseID, Type: kind, Title: "Suivi", Body: body, Visibility: v, OperatorID: testOperator})
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}
	if e, _, err = env.timelineSvc.Validate(env.ctx, e.ID, testOperator, ""); err != nil {
		t.Fatalf("validate entry: %v", err)
	}
	return e
}

// titledCaseDocument deposits a document with content and a title on a case;
// it returns the document and its current version.
func titledCaseDocument(t *testing.T, env *testEnv, caseID uuid.UUID, title string) (*document.Document, uuid.UUID) {
	t.Helper()
	upload, err := env.docSvc.IngestContent(env.ctx, strings.NewReader(title+" "+uniqueToken()), "doc.pdf", "application/pdf", testOperator)
	if err != nil {
		t.Fatal(err)
	}
	res, err := env.docSvc.Create(env.ctx, document.CreateInput{
		DocumentTypeCode: "REPORT", Title: title, ContentBlobID: &upload.Blob.ID, OperatorID: testOperator, LinkToCaseID: &caseID,
	})
	if err != nil {
		t.Fatalf("create document: %v", err)
	}
	return res.Document, *res.Document.CurrentVersionID
}

// assertCitizenAccessLogged checks the access log has the citizen's action on the subject.
func assertCitizenAccessLogged(t *testing.T, env *testEnv, c *portal.Citizen, subjectID uuid.UUID, action string) {
	t.Helper()
	var n int
	err := env.pool.QueryRow(env.ctx, `SELECT count(*) FROM access_audit_event
		WHERE user_id = $1 AND subject_id = $2 AND action = $3 AND outcome = 'GRANTED' AND access_source = 'REQUESTER'`,
		c.OperatorID(), subjectID, action).Scan(&n)
	if err != nil || n != 1 {
		t.Fatalf("the citizen's %s is in the access log: %d (%v)", action, n, err)
	}
}

// citizenText is every text of a request detail the citizen receives.
func citizenText(d *portal.RequestDetail) string {
	parts := []string{d.Request.Title, d.Request.CaseTypeLabel, d.Request.ServiceLabel}
	for _, e := range d.Entries {
		parts = append(parts, e.Title, e.Body)
	}
	for _, doc := range d.Documents {
		parts = append(parts, doc.Title)
	}
	return strings.Join(parts, "\n")
}

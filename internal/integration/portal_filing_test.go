package integration

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/casefile"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/portal"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/task"
)

// portalCaseType creates a case type and opens it to the portal with unit as
// its responsible unit; it checks the rules on the way.
func portalCaseType(t *testing.T, env *testEnv, unit uuid.UUID) string {
	t.Helper()
	ctx := env.ctx
	code := referenceCode("ITP")
	open := true
	if _, _, err := env.caseSvc.CreateCaseType(ctx, casefile.CaseTypeInput{
		Code: code, Label: "Guichet test", BusinessRefNamespace: "ITP", OperatorID: testOperator,
		Portal: casefile.PortalSettings{Open: true},
	}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a type open to the portal needs a responsible unit: %v", err)
	}
	if _, _, err := env.caseSvc.CreateCaseType(ctx, casefile.CaseTypeInput{
		Code: code, Label: "Guichet test", BusinessRefNamespace: "ITP", OperatorID: testOperator,
	}); err != nil {
		t.Fatalf("create case type: %v", err)
	}
	if _, _, err := env.caseSvc.UpdateCaseType(ctx, code, casefile.CaseTypeUpdate{
		OperatorID: testOperator, Portal: casefile.PortalUpdate{Open: &open},
	}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("opening a type without a responsible unit: %v", err)
	}
	label, help := "Signaler un problème", "Décrivez le lieu et le problème."
	entry, change, err := env.caseSvc.UpdateCaseType(ctx, code, casefile.CaseTypeUpdate{
		OperatorID: testOperator, Reason: "ouverture au guichet",
		Portal: casefile.PortalUpdate{ResponsibleOrgUnitID: &unit, Open: &open, Label: &label, Help: &help},
	})
	if err != nil || !entry.PortalOpen || entry.ResponsibleOrgUnitID == nil || *entry.ResponsibleOrgUnitID != unit ||
		change.AfterState["portal_open"] != true || change.AfterState["responsible_org_unit_id"] != unit.String() {
		t.Fatalf("open the type to the portal: %+v %+v (%v)", entry, change, err)
	}
	none := uuid.Nil
	if _, _, err := env.caseSvc.UpdateCaseType(ctx, code, casefile.CaseTypeUpdate{
		OperatorID: testOperator, Portal: casefile.PortalUpdate{ResponsibleOrgUnitID: &none},
	}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("removing the unit of an open type: %v", err)
	}
	return code
}

// TestPortalFiling covers GLD-101: a citizen files a request of a type open to
// the portal (case owned by the responsible unit, requester edge, attachment,
// filing and acknowledgement shared, triage task for the unit), within its
// daily quota, and withdraws it only while nobody took it in charge.
func TestPortalFiling(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	f := newPortalFixture(t, env)
	c, err := f.svc.Citizen(ctx, citizenToken(t, f.external, rights.ScopePortal))
	if err != nil {
		t.Fatal(err)
	}
	unit := newUnit(t, env, "SERVICE", "Service guichet "+uniqueToken(), nil)
	code := portalCaseType(t, env, unit.ID)

	types, err := f.svc.CaseTypes(ctx)
	if err != nil || !hasPortalType(types, code, "Signaler un problème") {
		t.Fatalf("the open type is offered with its portal label: %+v (%v)", types, err)
	}
	if _, err := f.svc.File(ctx, c, portal.FilingInput{CaseTypeCode: "GENERIC_REQUEST_" + uniqueToken(), Title: "x", Text: "y"}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a type the portal does not offer: %v", err)
	}

	upload, err := env.docSvc.IngestContent(ctx, strings.NewReader("photo "+uniqueToken()), "trou.jpg", "image/jpeg", c.OperatorID())
	if err != nil {
		t.Fatal(err)
	}
	detail, err := f.svc.File(ctx, c, portal.FilingInput{
		CaseTypeCode: code, Title: "Trou dans la chaussée", Text: "Un trou profond devant le numéro 12.",
		Attachments: []portal.Attachment{{ContentBlobID: upload.Blob.ID, Title: "Photo du trou"}},
	})
	if err != nil {
		t.Fatalf("file a request: %v", err)
	}
	assertFiled(t, env, c, unit.ID, detail)

	second, err := f.svc.File(ctx, c, portal.FilingInput{CaseTypeCode: code, Title: "Lampadaire", Text: "Éteint depuis lundi."})
	if err != nil {
		t.Fatalf("second filing: %v", err)
	}
	if _, err := f.svc.File(ctx, c, portal.FilingInput{CaseTypeCode: code, Title: "Encore", Text: "Troisième."}); !errors.Is(err, apperr.ErrResourceExhausted) {
		t.Fatalf("beyond the daily quota: %v", err)
	}
	assertWithdrawal(t, env, f, c, detail.Request.CaseID, second.Request.CaseID)
}

// hasPortalType tells whether the list offers code with label.
func hasPortalType(types []*portal.CaseType, code, label string) bool {
	for _, t := range types {
		if t.Code == code {
			return t.Label == label && t.Help != ""
		}
	}
	return false
}

// assertFiled checks a filed request as the citizen and the employees see it.
func assertFiled(t *testing.T, env *testEnv, c *portal.Citizen, unit uuid.UUID, detail *portal.RequestDetail) {
	t.Helper()
	ctx := env.ctx
	r := detail.Request
	if r.Status != int16(casefile.StatusOpen) || r.Namespace != "ITP" || r.BusinessRef == "" || !r.Withdrawable {
		t.Fatalf("the new request: %+v", r)
	}
	if len(detail.Entries) != 2 || len(detail.Documents) != 1 || !detail.Documents[0].FromRequester ||
		!detail.Entries[0].Filing || !detail.Entries[0].FromRequester || !detail.Entries[1].Acknowledgement {
		t.Fatalf("the filing, the acknowledgement and the photo are shared: %+v %+v", detail.Entries, detail.Documents)
	}
	if !strings.Contains(citizenText(detail), r.BusinessRef) || !strings.Contains(citizenText(detail), "Un trou profond") {
		t.Fatalf("the acknowledgement gives the reference: %s", citizenText(detail))
	}
	gov, err := core.GetRecordMetadataTx(ctx, env.pool, r.CaseID)
	if err != nil || gov.OwnerOrgID == nil || *gov.OwnerOrgID != unit || gov.OwnerUserID != "" || gov.CreatedBy != c.OperatorID() {
		t.Fatalf("the case belongs to the responsible unit: %+v (%v)", gov, err)
	}
	var citizenGrants, unitManage int
	if err := env.pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE grantee_user_id = $2),
		count(*) FILTER (WHERE grantee_subject_id = $3 AND level = $4 AND revoked_at IS NULL)
		FROM access_grant WHERE subject_id = $1`, r.CaseID, c.OperatorID(), unit, int16(rights.LevelManage)).Scan(&citizenGrants, &unitManage); err != nil {
		t.Fatal(err)
	}
	if citizenGrants != 0 || unitManage != 1 {
		t.Fatalf("no grant for the citizen (%d), MANAGE for the unit (%d)", citizenGrants, unitManage)
	}
	tasks, err := env.taskSvc.ListCase(ctx, task.CaseFilter{CaseID: r.CaseID})
	if err != nil || len(tasks.Tasks) != 1 {
		t.Fatalf("one triage task: %+v (%v)", tasks, err)
	}
	triage := tasks.Tasks[0]
	if triage.Origin != task.OriginPortal || triage.AssigneeOrgUnitID == nil || *triage.AssigneeOrgUnitID != unit || triage.Status != task.StatusOpen {
		t.Fatalf("the triage task goes to the unit: %+v", triage)
	}
}

// assertWithdrawal withdraws the second request, and refuses to withdraw the
// first once an employee started its triage task (or another citizen's).
func assertWithdrawal(t *testing.T, env *testEnv, f *portalFixture, c *portal.Citizen, first, second uuid.UUID) {
	t.Helper()
	ctx := env.ctx
	if _, err := f.svc.Withdraw(ctx, c, portal.WithdrawInput{CaseID: f.request.ID, Reason: "erreur"}); !errors.Is(err, apperr.ErrInvalidState) {
		t.Fatalf("a request the citizen did not file cannot be withdrawn: %v", err)
	}
	withdrawn, err := f.svc.Withdraw(ctx, c, portal.WithdrawInput{CaseID: second, Reason: "Le lampadaire a été réparé."})
	if err != nil || withdrawn.Request.Status != int16(casefile.StatusClosed) || withdrawn.Request.Withdrawable {
		t.Fatalf("withdraw: %+v (%v)", withdrawn, err)
	}
	if strings.Contains(citizenText(withdrawn), "retirée") {
		t.Fatalf("the closing reason stays internal: %s", citizenText(withdrawn))
	}
	tasks, err := env.taskSvc.ListCase(ctx, task.CaseFilter{CaseID: first})
	if err != nil || len(tasks.Tasks) != 1 {
		t.Fatal(err)
	}
	unitMember := newUser(t, env, "Ursula Guichet")
	member(t, env, unitMember, *tasks.Tasks[0].AssigneeOrgUnitID, "USER_MEMBER_OF_ORG_UNIT")
	if _, _, err := env.taskSvc.ChangeStatus(ctx, tasks.Tasks[0].ID, task.MoveStart, unitMember.UserID, ""); err != nil {
		t.Fatalf("a member of the unit takes the request in charge: %v", err)
	}
	if _, err := f.svc.Withdraw(ctx, c, portal.WithdrawInput{CaseID: first, Reason: "trop tard"}); !errors.Is(err, apperr.ErrInvalidState) {
		t.Fatalf("a request taken in charge cannot be withdrawn: %v", err)
	}
	if _, _, err := env.taskSvc.ChangeStatus(ctx, tasks.Tasks[0].ID, task.MoveComplete, unitMember.UserID, "qualifiée"); err != nil {
		t.Fatalf("the unit completes the triage task like a manual one: %v", err)
	}
}

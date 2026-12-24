package integration

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/actor"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/casefile"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/lettertemplate"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/ooxml"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/ooxml/ooxmltest"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/retention"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/thing"
)

// fakePDF stands for the conversion service.
type fakePDF struct{}

func (fakePDF) ConvertDOCX(_ context.Context, docx []byte) ([]byte, error) {
	return append([]byte("%PDF "), docx[:2]...), nil
}

// letterService is the letter template service of a test, with a fake converter.
func letterService(t *testing.T, env *testEnv) *lettertemplate.Service {
	t.Helper()
	svc, err := lettertemplate.NewService(env.pool, env.docSvc, env.store, fakePDF{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// letterCaseType creates a case type for one test, so its templates are its own.
func letterCaseType(t *testing.T, env *testEnv) string {
	t.Helper()
	return newRetentionCaseType(t, env, "")
}

// uploadLetter uploads the invented felling note, a word of its own in it (a
// blob is unique by content), and returns its blob.
func uploadLetter(t *testing.T, env *testEnv, operator string) uuid.UUID {
	t.Helper()
	return ingestAs(t, env, string(ooxmltest.FellingNoteWith(t, uniqueToken())), operator).Blob.ID
}

// place puts a field on a range of the body of the felling note.
func place(code string, paragraph, from, to int) lettertemplate.Placement {
	return lettertemplate.Placement{FieldCode: code, Part: ooxml.DocumentPart, Range: ooxml.Range{Paragraph: paragraph, From: from, To: to}}
}

// letterText returns the XML of the body of a stored DOCX.
func letterText(t *testing.T, env *testEnv, doc *document.Document) string {
	t.Helper()
	blob, err := env.docSvc.Content(env.ctx, testOperator, doc.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := env.store.Get(env.ctx, blob.StorageRef)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = obj.Close() }()
	raw, err := io.ReadAll(obj)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	part, err := zr.Open(ooxml.DocumentPart)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = part.Close() }()
	text, err := io.ReadAll(part)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// newTemplate creates a template holding the given fields.
func newTemplate(t *testing.T, env *testEnv, svc *lettertemplate.Service, typeCode string, placements ...lettertemplate.Placement) *lettertemplate.Template {
	t.Helper()
	tpl, change, err := svc.Create(env.ctx, lettertemplate.CreateInput{
		Name: "Préavis " + uniqueToken(), CaseTypeCode: typeCode, ContentBlobID: uploadLetter(t, env, testOperator),
		Placements: placements, OperatorID: testOperator, Reason: "nouveau modèle",
	})
	if err != nil {
		t.Fatalf("create template: %v", err)
	}
	if tpl.Current.VersionNo != 1 || change.Catalogue != core.CatalogueLetterTemplate || change.Code != tpl.ID.String() {
		t.Fatalf("version 1, logged: %+v %+v", tpl.Current, change)
	}
	return tpl
}

// letterCase creates a case of a type.
func letterCase(t *testing.T, env *testEnv, typeCode string, confidentiality int32) *casefile.Case {
	t.Helper()
	in := caseInput("Abattage "+uniqueToken(), confidentiality)
	in.CaseTypeCode = typeCode
	c, _, err := env.caseSvc.Create(env.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// newOwner creates an organization with an address and links it as the owner.
func newOwner(t *testing.T, env *testEnv, caseID uuid.UUID, confidentiality int32) *actor.Actor {
	t.Helper()
	name := "Hoirie " + uniqueToken()
	a, _, err := env.actorSvc.Create(env.ctx, actor.CreateInput{
		ActorKind: actor.KindOrganization, DisplayName: name, LegalName: name, OperatorID: testOperator,
		Governance: core.CreateSubjectInput{ConfidentialityLevel: confidentiality},
	})
	if err != nil {
		t.Fatal(err)
	}
	link(t, env, caseID, core.LinkInput{TargetSubjectID: a.ID, RelationshipTypeCode: "CASE_HAS_ACTOR_OWNER"})
	return a
}

// newTree creates a tree the case concerns.
func newTree(t *testing.T, env *testEnv, caseID uuid.UUID, confidentiality int32) *thing.Thing {
	t.Helper()
	tree, _, err := env.thingSvc.Create(env.ctx, thing.CreateInput{
		TypeCode: "TREE", Name: "Chêne " + uniqueToken(), OperatorID: testOperator, Governance: core.CreateSubjectInput{ConfidentialityLevel: confidentiality},
	})
	if err != nil {
		t.Fatal(err)
	}
	link(t, env, caseID, core.LinkInput{TargetSubjectID: tree.ID, RelationshipTypeCode: "CASE_CONCERNS_THING"})
	return tree
}

// TestLetterTemplateVersions covers the preparation of GLD-119: versions are
// numbered, immutable and never overwrite one another, the original letter is
// kept, and what a template holds is unique, logged and active or not.
func TestLetterTemplateVersions(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	svc := letterService(t, env)
	typeCode := letterCaseType(t, env)
	reference := place("case.reference", 2, 6, 12)
	tpl := newTemplate(t, env, svc, typeCode, reference)

	letter, err := svc.Outline(ctx, nil, &tpl.ID, testOperator)
	if err != nil || !slices.Equal(letter.Placements, []lettertemplate.Placement{reference}) {
		t.Fatalf("the fields are read back from the template: %+v (%v)", letter, err)
	}
	second := lettertemplate.VersionInput{TemplateID: tpl.ID, ExpectedVersionNo: 1, OperatorID: testOperator, Comment: "auteur ajouté",
		Placements: []lettertemplate.Placement{reference, place("letter.date", 14, 0, 12)}}
	updated, _, err := svc.AddVersion(ctx, second)
	if err != nil || updated.Current.VersionNo != 2 || len(updated.Current.FieldCodes) != 2 || updated.Current.SourceBlobID != tpl.Current.SourceBlobID {
		t.Fatalf("version 2 from the same letter: %+v (%v)", updated, err)
	}
	if _, _, err := svc.AddVersion(ctx, second); !errors.Is(err, apperr.ErrStaleVersion) {
		t.Fatalf("a version prepared from an old one: %v", err)
	}
	gone := second
	gone.Placements = []lettertemplate.Placement{place("letter.date", 9999, 0, 1)}
	if _, _, err := svc.AddVersion(ctx, gone); !errors.Is(err, apperr.ErrStaleVersion) {
		t.Fatalf("the newer version is told before positions it does not have: %v", err)
	}
	if _, versions, err := svc.Get(ctx, tpl.ID); err != nil || len(versions) != 2 || versions[1].DocumentBlobID != tpl.Current.DocumentBlobID {
		t.Fatalf("version 1 is unchanged: %+v (%v)", versions, err)
	}
	for _, statement := range []string{`UPDATE letter_template_version SET comment = 'x' WHERE template_id = $1`, `DELETE FROM letter_template_version WHERE template_id = $1`} {
		if _, err := env.pool.Exec(ctx, statement, tpl.ID); err == nil {
			t.Fatalf("a version is immutable: %s", statement)
		}
	}

	in := lettertemplate.CreateInput{Name: strings.ToUpper(tpl.Name), CaseTypeCode: typeCode, ContentBlobID: uploadLetter(t, env, testOperator),
		Placements: []lettertemplate.Placement{reference}, OperatorID: testOperator, Reason: "x"}
	if _, _, err := svc.Create(ctx, in); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("the name is unique in the case type: %v", err)
	}
	in.Name, in.CaseTypeCode = "Autre", "NO_SUCH_TYPE"
	if _, _, err := svc.Create(ctx, in); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("an unknown case type: %v", err)
	}
	in.CaseTypeCode, in.ContentBlobID = typeCode, ingest(t, env, "%PDF pas une lettre "+uniqueToken()).Blob.ID
	if _, _, err := svc.Create(ctx, in); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a PDF is not a letter: %v", err)
	}
	in.ContentBlobID = uploadLetter(t, env, newUser(t, env, "Autre Personne").UserID)
	if _, _, err := svc.Create(ctx, in); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("someone else's upload is not found: %v", err)
	}

	off := false
	if _, _, err := svc.Update(ctx, lettertemplate.UpdateInput{ID: tpl.ID, IsActive: &off, OperatorID: testOperator, Reason: "remplacé"}); err != nil {
		t.Fatal(err)
	}
	if active, err := svc.List(ctx, typeCode, false); err != nil || len(active) != 0 {
		t.Fatalf("a withdrawn template is no longer offered: %v (%v)", active, err)
	}
	if all, err := svc.List(ctx, typeCode, true); err != nil || len(all) != 1 || all[0].Current == nil {
		t.Fatalf("it is still listed to its manager: %v (%v)", all, err)
	}
	c := letterCase(t, env, typeCode, 0)
	if _, err := svc.Generate(ctx, lettertemplate.GenerateInput{CaseID: c.ID, TemplateID: tpl.ID, OperatorID: testOperator}); !errors.Is(err, apperr.ErrInvalidState) {
		t.Fatalf("a withdrawn template produces nothing: %v", err)
	}
}

// TestGenerateLetter covers the production of GLD-119: the letter is a draft
// document of the case holding the case's data, its version of the template in
// the audit; nothing is deposited when a required value is missing, and what
// the operator may not read is missing to them.
func TestGenerateLetter(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	svc := letterService(t, env)
	typeCode := letterCaseType(t, env)
	tpl := newTemplate(t, env, svc, typeCode, place("case.title", 2, 6, 12), place("owner.name", 11, 0, 25), place("trees[].name", 27, 0, 26))
	c := letterCase(t, env, typeCode, 0)
	in := lettertemplate.GenerateInput{CaseID: c.ID, TemplateID: tpl.ID, OperatorID: testOperator}

	if _, err := svc.Generate(ctx, in); !errors.Is(err, apperr.ErrInvalidState) || !strings.Contains(err.Error(), "owner.name") {
		t.Fatalf("a missing required value is named: %v", err)
	}
	if docs := caseDocuments(t, env, c.ID); docs != 0 {
		t.Fatalf("nothing is deposited: %d documents", docs)
	}
	owner, tree := newOwner(t, env, c.ID, 0), newTree(t, env, c.ID, 0)
	secretTree := newTree(t, env, c.ID, rights.ConfidentialLevel)
	x := newUser(t, env, "Xavier Lettre")
	grant(t, env, c.ID, rights.GranteeUser, x.UserID, rights.LevelContribute)
	in.OperatorID = x.UserID
	res, err := svc.Generate(ctx, in)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	doc := res.Document
	if doc.Title != tpl.Name || doc.CurrentVersion == nil || doc.CurrentVersion.IsFinal || doc.RecordMetadata.OwnerUserID != x.UserID {
		t.Fatalf("a draft document of its author: %+v", doc)
	}
	text := letterText(t, env, doc)
	for _, want := range []string{owner.DisplayName, tree.Name} {
		if !strings.Contains(text, want) {
			t.Errorf("the letter names %s", want)
		}
	}
	if strings.Contains(text, secretTree.Name) || strings.Contains(text, "Tilleul") {
		t.Error("neither a tree its author may not read nor the example rows are in the letter")
	}
	if caseDocuments(t, env, c.ID) != 1 {
		t.Error("the letter is a document of the case")
	}
	assertLetterOrigin(t, env, doc.ID, tpl)
	if reads := subjectAccessLog(t, env, owner.ID, viewerOf(t, env, testOperator)); !slices.ContainsFunc(reads, func(e *rights.AccessAuditEvent) bool { return e.UserID == x.UserID }) {
		t.Errorf("the read of the owner is logged: %+v", reads)
	}

	pdf, err := svc.PDF(ctx, x.UserID, doc.ID, nil)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF PK")) {
		t.Errorf("the letter converts to PDF: %q (%v)", pdf, err)
	}
	if _, err := svc.PDF(ctx, testOperator, caseDocument(t, env, c.ID, "%PDF "+uniqueToken(), 0).ID, nil); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("only a DOCX is converted: %v", err)
	}
}

// TestGenerateLetterRefusals covers who may produce a letter, and on what.
func TestGenerateLetterRefusals(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	svc := letterService(t, env)
	typeCode := letterCaseType(t, env)
	tpl := newTemplate(t, env, svc, typeCode, place("owner.name", 11, 0, 25))
	c := letterCase(t, env, typeCode, 0)
	x := newUser(t, env, "Xénia Lettre")
	generate := func(caseID uuid.UUID, operator string) error {
		_, err := svc.Generate(ctx, lettertemplate.GenerateInput{CaseID: caseID, TemplateID: tpl.ID, OperatorID: operator})
		return err
	}
	denied(t, "a reader of the case", generate(c.ID, x.UserID))

	grant(t, env, c.ID, rights.GranteeUser, x.UserID, rights.LevelContribute)
	owner := newOwner(t, env, c.ID, rights.ConfidentialLevel)
	if err := generate(c.ID, x.UserID); !errors.Is(err, apperr.ErrInvalidState) || strings.Contains(err.Error(), owner.DisplayName) {
		t.Fatalf("an owner the author may not read is missing: %v", err)
	}
	if err := generate(c.ID, testOperator); err != nil {
		t.Fatalf("its creator reads it: %v", err)
	}
	other := letterCase(t, env, "GENERIC_REQUEST", 0)
	grant(t, env, other.ID, rights.GranteeUser, x.UserID, rights.LevelContribute)
	if err := generate(other.ID, x.UserID); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a case of another type: %v", err)
	}
	if reads := subjectAccessLog(t, env, other.ID, viewerOf(t, env, testOperator)); !slices.ContainsFunc(reads, func(e *rights.AccessAuditEvent) bool { return e.UserID == x.UserID }) {
		t.Errorf("the read of the case is logged although the letter is refused: %+v", reads)
	}
	transition(t, env, c.ID, casefile.StatusClosed, "terminé")
	if err := generate(c.ID, testOperator); !errors.Is(err, apperr.ErrInvalidState) && !errors.Is(err, apperr.ErrLocked) {
		t.Fatalf("a closed case: %v", err)
	}
}

// TestLetterValues covers where the values come from: the reference of the case,
// the principal address, the unit linked as manager before the owning one, the
// parcels, and the notice when an actor was chosen among several.
func TestLetterValues(t *testing.T) {
	env := newTestEnv(t)
	svc := letterService(t, env)
	// Three paragraphs of the letter hold enough text for six fields.
	tpl := newTemplate(t, env, svc, "GENERIC_REQUEST", place("case.reference", 2, 6, 12), place("requester.name", 11, 0, 7), place("requester.address", 11, 8, 10),
		place("manager.name", 14, 0, 4), place("case.parcel_numbers", 14, 5, 7), place("letter.author", 14, 8, 10))
	owning, managing := newUnit(t, env, "SERVICE", "Service "+uniqueToken(), nil), newUnit(t, env, "SERVICE", "Parcs "+uniqueToken(), nil)
	in := caseInput("Valeurs "+uniqueToken(), 0)
	in.Governance.OwnerOrgID = &owning.ID
	c, _, err := env.caseSvc.Create(env.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := env.actorSvc.Create(env.ctx, actor.CreateInput{
		ActorKind: actor.KindOrganization, DisplayName: "Régie " + uniqueToken(), LegalName: "Régie Inventée", OperatorID: testOperator,
		Addresses: []actor.AddressInput{{AddressType: actor.AddressTypeHeadOffice, Street: "Chemin Inventé", HouseNumber: "5", PostalCode: "1000", Locality: "Goéland-sur-Lac"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{first.ID, newActor(t, env).ID} {
		link(t, env, c.ID, core.LinkInput{TargetSubjectID: id, RelationshipTypeCode: "CASE_HAS_ACTOR_REQUESTER"})
	}
	var reference string
	if err := env.pool.QueryRow(env.ctx, `SELECT business_ref FROM subject_ref WHERE id = $1`, c.ID).Scan(&reference); err != nil || reference == "" {
		t.Fatalf("the case has a reference: %q (%v)", reference, err)
	}
	number := uniqueToken()
	parcel, _, err := env.thingSvc.Create(env.ctx, thing.CreateInput{TypeCode: "PARCEL", OperatorID: testOperator, Parcel: &thing.Parcel{CommuneOFS: 5586, ParcelNumber: number}})
	if err != nil {
		t.Fatal(err)
	}
	link(t, env, c.ID, core.LinkInput{TargetSubjectID: parcel.ID, RelationshipTypeCode: "CASE_CONCERNS_THING"})
	author := newUser(t, env, "Dominique Autrice")
	grant(t, env, c.ID, rights.GranteeUser, author.UserID, rights.LevelContribute)
	generate := func(want ...string) *lettertemplate.GenerateResult {
		t.Helper()
		res, err := svc.Generate(env.ctx, lettertemplate.GenerateInput{CaseID: c.ID, TemplateID: tpl.ID, OperatorID: author.UserID})
		if err != nil {
			t.Fatal(err)
		}
		text := letterText(t, env, res.Document)
		for _, w := range want {
			if !strings.Contains(text, w) {
				t.Errorf("the letter holds %q", w)
			}
		}
		return res
	}
	res := generate(reference, first.DisplayName, "Chemin Inventé 5", "1000 Goéland-sur-Lac", owning.Label, number, author.DisplayName)
	if !slices.Contains(res.Notices, lettertemplate.Notice{Kind: lettertemplate.NoticeSeveral, FieldCode: "requester.name"}) {
		t.Errorf("a requester chosen among two is reported: %v", res.Notices)
	}
	link(t, env, c.ID, core.LinkInput{TargetSubjectID: managing.ID, RelationshipTypeCode: "CASE_HAS_ORG_UNIT_MANAGER"})
	generate(managing.Label)
}

// caseDocuments counts the documents linked to a case.
func caseDocuments(t *testing.T, env *testEnv, caseID uuid.UUID) int {
	t.Helper()
	var n int
	if err := env.pool.QueryRow(env.ctx, `SELECT count(*) FROM subject_relationship r JOIN document d ON d.id = r.target_subject_id WHERE r.source_subject_id = $1`, caseID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// assertLetterOrigin requires the creation event to name the template version.
func assertLetterOrigin(t *testing.T, env *testEnv, docID uuid.UUID, tpl *lettertemplate.Template) {
	t.Helper()
	var raw []byte
	if err := env.pool.QueryRow(env.ctx, `SELECT metadata FROM audit_event WHERE subject_id = $1 AND event_type = 'DOCUMENT_CREATED'`, docID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var origin map[string]any
	if err := json.Unmarshal(raw, &origin); err != nil {
		t.Fatal(err)
	}
	if origin["letter_template_version_id"] != tpl.Current.ID.String() || origin["letter_template_version_no"] != float64(1) {
		t.Errorf("the audit names the version of the template: %v", origin)
	}
}

// TestTemplateSavedDuringElimination covers the race of the two: a template
// version taking the file of an eliminated document, saved but not committed
// when the elimination starts, keeps its letter.
func TestTemplateSavedDuringElimination(t *testing.T) {
	env := newTestEnv(t)
	typeCode := dueNowCaseType(t, env, retention.DispositionDestroy)
	tpl := newTemplate(t, env, letterService(t, env), typeCode, place("case.reference", 2, 6, 12))
	blob := uploadLetter(t, env, testOperator)
	bordereau, archivist := approvedElimination(t, env, typeCode, blob)

	tx, err := env.pool.Begin(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(env.ctx) }()
	if _, err := document.LockUploadTx(env.ctx, tx, blob, testOperator); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(env.ctx, `INSERT INTO letter_template_version (template_id, version_no, source_blob_id, document_blob_id, field_codes, comment, created_by)
		VALUES ($1, 2, $2, $2, '{case.reference}', '', $3)`, tpl.ID, blob, testOperator); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := env.retentionSvc.Execute(env.ctx, bordereau, archivist)
		done <- err
	}()
	waitForBlockedQuery(t, env, "content_blob")
	if err := tx.Commit(env.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	assertBlobHeld(t, env, blob, "the letter taken by a template during the elimination")
}

// waitForBlockedQuery waits until a statement naming a table waits for a lock.
func waitForBlockedQuery(t *testing.T, env *testEnv, table string) {
	t.Helper()
	for range 100 {
		var blocked bool
		if err := env.pool.QueryRow(env.ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE datname = current_database() AND pid <> pg_backend_pid() AND wait_event_type = 'Lock' AND query LIKE '%' || $1 || '%')`, table).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("no statement waited for the lock")
}

// approvedElimination closes a case holding one document on a blob and approves
// its elimination; it returns the bordereau and who may execute it.
func approvedElimination(t *testing.T, env *testEnv, typeCode string, blob uuid.UUID) (bordereau uuid.UUID, archivist string) {
	t.Helper()
	c := letterCase(t, env, typeCode, 0)
	link(t, env, c.ID, core.LinkInput{TargetSubjectID: createDocumentOn(t, env, blob), RelationshipTypeCode: "CASE_HAS_DOCUMENT"})
	transition(t, env, c.ID, casefile.StatusClosed, "terminé")
	archivist = newUser(t, env, "Aline Archiviste").UserID
	b, err := env.retentionSvc.CreateBordereau(env.ctx, retention.BordereauInput{
		Disposition: retention.DispositionDestroy, Reason: "élimination", CaseIDs: []uuid.UUID{c.ID}, OperatorID: archivist,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.retentionSvc.Decide(env.ctx, retention.DecisionInput{ItemID: b.Items[0].ID, Approve: true, Reason: "ok", OperatorID: testOperator}); err != nil {
		t.Fatal(err)
	}
	return b.ID, archivist
}

// TestTemplateLettersAreKept covers the two destructions of bytes: neither the
// collection of orphan uploads (GLD-045) nor an elimination (GLD-077) destroys
// the letters a template holds.
func TestTemplateLettersAreKept(t *testing.T) {
	env := newTestEnv(t)
	svc := letterService(t, env)
	typeCode := dueNowCaseType(t, env, retention.DispositionDestroy)
	tpl := newTemplate(t, env, svc, typeCode, place("case.reference", 2, 6, 12))
	source, working := tpl.Current.SourceBlobID, tpl.Current.DocumentBlobID
	unused := uploadLetter(t, env, testOperator)
	backdate(t, env, source, working, unused)
	collector, err := document.NewOrphanCollector(env.pool, env.store, document.OrphanConfig{TTL: 24 * time.Hour}, nil)
	if err != nil {
		t.Fatal(err)
	}
	collect(t, collector)
	assertBlobHeld(t, env, source, "the original letter")
	assertBlobHeld(t, env, working, "the working copy")
	var disposed bool
	if err := env.pool.QueryRow(env.ctx, `SELECT disposed_at IS NOT NULL FROM content_blob WHERE id = $1`, unused).Scan(&disposed); err != nil || !disposed {
		t.Fatalf("a letter never made a template is collected: %v (%v)", disposed, err)
	}

	// The same letter is also a document of a case eliminated.
	bordereau, archivist := approvedElimination(t, env, typeCode, source)
	if _, err := env.retentionSvc.Execute(env.ctx, bordereau, archivist); err != nil {
		t.Fatal(err)
	}
	assertBlobHeld(t, env, source, "the original letter, its document eliminated")
}

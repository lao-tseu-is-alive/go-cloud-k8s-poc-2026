package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore/s3store"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore/s3store/s3storetest"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/coretest"
	coremodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/module"
)

// The end-to-end scenario of spec v2 §50, played over HTTP against the real
// server handler exactly as the SPA does (REST JSON through the Vanguard
// transcoder, dev-mode bearer tokens). It covers what the domain integration
// tests cannot: authentication and scopes, protovalidate, error mapping, the
// REST bindings and the module wiring. It needs a disposable PostGIS database:
//
//	GOELAND_TEST_DATABASE_URL='postgres://postgres@127.0.0.1:5432/goeland_e2e?sslmode=disable' \
//	    go test ./internal/app -run TestScenarioV2
//
// Steps 26-27 (AI proposal, GLD-030) need an agent, which no HTTP client can
// be: TestDemoSeed plays them through the MCP endpoint (checkMCPProposals).

const (
	adminToken  = "e2e-admin-token"
	writerToken = "e2e-writer-token"
)

// e2e is a running server and a JSON client for it.
type e2e struct {
	t      *testing.T
	admin  *httptest.Server
	writer *httptest.Server
	// adminApp is the application behind admin; tests drive its export worker.
	adminApp *application
	// operators are the dev user ids of the two servers.
	operators []string
}

// newE2E starts two servers on the test database: one whose dev user is an
// administrator, one whose dev user only reads and writes.
func newE2E(t *testing.T) *e2e {
	t.Helper()
	dsn := runtimeDatabaseURL(t, coretest.TestDatabaseURL(t, "end-to-end tests"))
	var adminApp *application
	storeCfg := e2eBlobStore(t)
	start := func(token string, userID int64, name string, admin bool) *httptest.Server {
		cfg := storeCfg
		cfg.DB.URL, cfg.DB.Migrate, cfg.Auth.Mode, cfg.Auth.DevToken, cfg.Auth.DevUserID = dsn, migrateVerify, "dev", token, userID
		cfg.Auth.DevUserEmail, cfg.Auth.DevDisplayName, cfg.Auth.DevUserAdmin = name+"@e2e.test", name, admin
		cfg.DB.MaxConnections, cfg.HTTP.RequestTimeout, cfg.Storage.MaxUploadBytes, cfg.HTTP.ShutdownPeriod = 4, 10*time.Second, 1<<20, time.Second
		app, err := newApplication(context.Background(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if err != nil {
			t.Fatalf("start server: %v", err)
		}
		srv := httptest.NewServer(app.handler)
		t.Cleanup(func() { srv.Close(); app.close() })
		if admin {
			adminApp = app
		}
		return srv
	}
	base := 900_000 + rand.Int64N(90_000)
	e := &e2e{
		t:      t,
		admin:  start(adminToken, base, "Admin E2E", true),
		writer: start(writerToken, base+1, "Writer E2E", false),
	}
	e.adminApp = adminApp
	if can, err := coremodule.CanAlterSchema(context.Background(), adminApp.pool); err != nil || can {
		t.Fatalf("the servers must run as the runtime role, not the schema owner: %v (%v)", can, err)
	}
	e.operators = []string{strconv.FormatInt(base, 10), strconv.FormatInt(base+1, 10)}
	return e
}

// e2eSPA stands for the built SPA the command embeds: an index.html is
// enough for the deep-link fallback the scenario checks.
var e2eSPA = fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Goéland</title>")}}

// e2eBlobStore is the base configuration of the end-to-end servers: the blob
// store both share, a fresh prefix of the test S3 bucket when one is
// configured (GLD-020, as in CI), else a temporary directory, and the SPA.
func e2eBlobStore(t *testing.T) serverConfig {
	t.Helper()
	cfg := serverConfig{Storage: storageSettings{Backend: blobStoreFile, DocumentPath: t.TempDir()}, spa: e2eSPA}
	if env, ok := s3storetest.FromEnv(); ok {
		cfg.Storage.Backend = blobStoreS3
		cfg.Storage.S3 = s3store.Config{
			Endpoint: env.Endpoint, Region: env.Region, Bucket: env.Bucket, Prefix: "goeland-e2e/" + uuid.NewString(),
			AccessKeyID: env.AccessKeyID, SecretAccessKey: env.SecretAccessKey,
		}
	}
	return cfg
}

// runtimeDatabaseURL migrates the test database as its owner, as
// `goeland-server migrate` does, and returns the DSN of a fresh runtime role
// (GLD-046): the servers run with only the privileges production gives them.
func runtimeDatabaseURL(t *testing.T, ownerDSN string) string {
	t.Helper()
	owner, err := pgxpool.New(context.Background(), ownerDSN)
	if err != nil {
		t.Fatalf("connect as owner: %v", err)
	}
	t.Cleanup(owner.Close)
	if err := coremodule.Migrate(context.Background(), owner); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return coretest.RuntimeRoleURL(t, owner, ownerDSN)
}

// reply is a decoded JSON response.
type reply struct {
	status int
	body   map[string]any
}

// call sends a JSON request to srv with token ("" for none) and decodes the reply.
func (e *e2e) call(srv *httptest.Server, token, method, path string, body any) reply {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("encode %s %s: %v", method, path, err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, srv.URL+path, reader)
	if err != nil {
		e.t.Fatalf("request %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return e.send(req)
}

// send runs a request and decodes a JSON object reply (an empty object otherwise).
func (e *e2e) send(req *http.Request) reply {
	e.t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", req.Method, req.URL.Path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	out := reply{status: resp.StatusCode, body: map[string]any{}}
	_ = json.Unmarshal(raw, &out.body)
	return out
}

// ok calls as the administrator and requires a 2xx reply.
func (e *e2e) ok(method, path string, body any) map[string]any {
	e.t.Helper()
	r := e.call(e.admin, adminToken, method, path, body)
	if r.status/100 != 2 {
		e.t.Fatalf("%s %s: HTTP %d %v", method, path, r.status, r.body)
	}
	return r.body
}

// fails calls as the administrator and requires the given gRPC status code
// (the REST error body carries it as "code").
func (e *e2e) fails(code int, method, path string, body any) {
	e.t.Helper()
	e.expect(e.call(e.admin, adminToken, method, path, body), code, method+" "+path)
}

// expect requires a reply to carry the gRPC status code.
func (e *e2e) expect(r reply, code int, what string) {
	e.t.Helper()
	if got, _ := r.body["code"].(float64); int(got) != code || r.status/100 == 2 {
		e.t.Fatalf("%s: want gRPC code %d, got HTTP %d %v", what, code, r.status, r.body)
	}
}

// gRPC status codes asserted by the scenario.
const (
	codeInvalidArgument    = 3
	codePermissionDenied   = 7
	codeFailedPrecondition = 9
	codeAborted            = 10
	codeUnauthenticated    = 16
)

// str walks a decoded JSON object along keys and returns the string found.
func str(v any, keys ...string) string {
	for _, k := range keys {
		m, _ := v.(map[string]any)
		v = m[k]
	}
	s, _ := v.(string)
	return s
}

// list walks a decoded JSON object along keys and returns the array found.
func list(v any, keys ...string) []any {
	for _, k := range keys {
		m, _ := v.(map[string]any)
		v = m[k]
	}
	a, _ := v.([]any)
	return a
}

// square is an LV95 GeoJSON square of side metres at (e, n).
func square(e, n, side float64) string {
	return fmt.Sprintf(`{"type":"Polygon","coordinates":[[[%[1]g,%[2]g],[%[3]g,%[2]g],[%[3]g,%[4]g],[%[1]g,%[4]g],[%[1]g,%[2]g]]]}`, e, n, e+side, n+side)
}

// scenario carries the ids shared by the steps.
type scenario struct {
	*e2e
	token                              string
	userID, userSubject                string
	unitA, unitB                       string
	caseA, caseB                       string
	parcel, building                   string
	person, organization               string
	document                           string
	entry, taskA, taskB, circulationID string
}

// TestScenarioV2 plays the v2 §50 scenario end to end.
func TestScenarioV2(t *testing.T) {
	s := &scenario{e2e: newE2E(t), token: strings.ReplaceAll(uuid.NewString(), "-", "")[:10]}
	start := time.Now()
	s.platform()
	s.steps01to04()
	s.steps05to12()
	s.steps13to18()
	s.steps19to21()
	s.steps22to23()
	s.steps24to25()
	t.Log("steps 26-27 (AI proposal with human validation): played by TestDemoSeed through the MCP endpoint")
	s.step28()
	s.step29()
	s.step30()
	s.step31()
	s.outboxCoverage(start)
}

// outboxCoverage checks the v2 §54 criterion "mutation + audit + outbox"
// (GLD-028): every audit event the scenario's operators wrote has its outbox
// event. Other test packages share the database and may purge their own
// events meanwhile, so only this run's operators are counted.
func (s *scenario) outboxCoverage(since time.Time) {
	var audits, missing int
	err := s.adminApp.pool.QueryRow(context.Background(), `
SELECT count(*), count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM outbox_event o WHERE o.audit_event_id = a.id))
FROM audit_event a WHERE a.occurred_at >= $1 AND a.actor_user_id = ANY($2)`, since, s.operators).Scan(&audits, &missing)
	if err != nil || audits == 0 || missing != 0 {
		s.t.Fatalf("every audit event has its outbox event: %d audits, %d without (%v)", audits, missing, err)
	}
}

// platform checks the probes, the SPA fallback and authentication.
func (s *scenario) platform() {
	for _, path := range []string{"/health", "/readiness", "/cases/any/deep/link"} {
		resp, err := http.Get(s.admin.URL + path)
		if err != nil || resp.StatusCode != http.StatusOK {
			s.t.Fatalf("GET %s: %v %v", path, resp, err)
		}
		_ = resp.Body.Close()
	}
	s.expect(s.call(s.admin, "", "GET", "/api/me", nil), codeUnauthenticated, "no token")
	s.expect(s.call(s.admin, "not-the-token", "GET", "/api/me", nil), codeUnauthenticated, "wrong token")
}

// steps01to04: internal user, two org units, an OPC case with its business reference.
func (s *scenario) steps01to04() {
	me := s.ok("GET", "/api/me", nil)
	s.userID, s.userSubject = str(me, "user", "id"), str(me, "user", "subjectId")
	if s.userSubject == "" {
		s.t.Fatalf("step 1: the caller is recorded as a USER subject: %v", me)
	}
	unit := func(label string) string {
		return str(s.ok("POST", "/api/org-units", map[string]any{"orgUnitTypeCode": "SERVICE", "label": label + " " + s.token, "abbreviation": "E2E"}), "orgUnit", "subjectRef", "id")
	}
	s.unitA, s.unitB = unit("Service urbanisme"), unit("Service du feu")
	s.expect(s.call(s.writer, writerToken, "POST", "/api/org-units", map[string]any{"orgUnitTypeCode": "SERVICE", "label": "Interdit"}),
		codePermissionDenied, "step 2: org units need goeland:admin")

	c := s.ok("POST", "/api/cases", map[string]any{"caseTypeCode": "OPC_DEMANDE_PC", "title": "Permis E2E " + s.token})
	s.caseA = str(c, "case", "subjectRef", "id")
	if str(c, "case", "subjectRef", "businessRefNamespace") != "OPC" || str(c, "case", "subjectRef", "businessRef") == "" {
		s.t.Fatalf("step 4: the OPC reference is allocated: %v", c)
	}
	s.fails(codeInvalidArgument, "POST", "/api/cases", map[string]any{"caseTypeCode": "OPC_DEMANDE_PC", "title": ""})
	s.staleEditConflicts(str(c, "case", "title"))
}

// staleEditConflicts: an edit based on a replaced version answers 409
// ABORTED (GLD-106), so the SPA can merge or reload.
func (s *scenario) staleEditConflicts(title string) {
	got := s.ok("GET", "/api/cases/"+s.caseA, nil)
	version, _ := got["case"].(map[string]any)["recordMetadata"].(map[string]any)["version"].(float64)
	if version < 1 {
		s.t.Fatalf("step 4: a case carries its record version: %v", got)
	}
	edit := map[string]any{"title": title, "description": "Première", "expectedVersion": version}
	s.ok("PATCH", "/api/cases/"+s.caseA, edit)
	edit["description"] = "Seconde"
	r := s.call(s.admin, adminToken, "PATCH", "/api/cases/"+s.caseA, edit)
	if r.status != http.StatusConflict {
		s.t.Fatalf("step 4: a stale edit answers 409, got HTTP %d %v", r.status, r.body)
	}
	s.expect(r, codeAborted, "step 4: a stale edit is ABORTED")
}

// steps05to12: parcel, building, person, organization and their links to the case.
func (s *scenario) steps05to12() {
	e0, n0 := 2_538_000+float64(rand.IntN(1000))*10, 1_152_000+float64(rand.IntN(1000))*10
	s.parcel = str(s.ok("POST", "/api/things", map[string]any{
		"thingTypeCode": "PARCEL", "name": "Parcelle E2E", "geometryGeojson": square(e0, n0, 50),
		"parcel": map[string]any{"communeOfs": 5586, "parcelNumber": fmt.Sprintf("E2E%d", rand.IntN(1_000_000))},
	}), "thing", "subjectRef", "id")
	s.building = str(s.ok("POST", "/api/things", map[string]any{
		"thingTypeCode": "BUILDING", "name": "Bâtiment E2E", "geometryGeojson": square(e0+10, n0+10, 20),
		"building": map[string]any{"egid": 100_000_000 + rand.IntN(800_000_000)},
	}), "thing", "subjectRef", "id")
	s.person = str(s.ok("POST", "/api/actors", map[string]any{
		"actorKind": "ACTOR_KIND_PERSON", "person": map[string]any{"lastName": "Requérant " + s.token, "firstName": "Jeanne"},
	}), "actor", "subjectRef", "id")
	s.organization = str(s.ok("POST", "/api/actors", map[string]any{
		"actorKind": "ACTOR_KIND_ORGANIZATION", "displayName": "Architectes E2E " + s.token, "organization": map[string]any{"legalName": "Architectes E2E SA " + s.token},
	}), "actor", "subjectRef", "id")
	for _, l := range [][3]string{
		{s.caseA, s.parcel, "CASE_CONCERNS_THING"},
		{s.caseA, s.building, "CASE_CONCERNS_THING"},
		{s.caseA, s.person, "CASE_HAS_ACTOR_REQUESTER"},
		{s.caseA, s.organization, "CASE_HAS_ACTOR_MANDATEE"},
	} {
		s.link(l[0], l[1], l[2])
	}
	s.fails(codeFailedPrecondition, "POST", "/api/relationships", map[string]any{
		"sourceSubjectId": s.caseA, "targetSubjectId": s.person, "relationshipTypeCode": "CASE_CONCERNS_THING",
	})
}

// link creates a typed relationship.
func (s *scenario) link(source, target, typeCode string) {
	s.ok("POST", "/api/relationships", map[string]any{"sourceSubjectId": source, "targetSubjectId": target, "relationshipTypeCode": typeCode})
}

// upload posts bytes to the out-of-proto upload endpoint and returns the blob id.
func (s *scenario) upload(content string) (string, bool) {
	s.t.Helper()
	return s.uploadAs("plan.pdf", content)
}

// uploadAs is upload under a file name.
func (s *scenario) uploadAs(name, content string) (string, bool) {
	s.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile("file", name)
	_, _ = part.Write([]byte(content))
	_ = w.Close()
	req, _ := http.NewRequest("POST", s.admin.URL+"/api/documents/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+adminToken)
	r := s.send(req)
	if r.status != http.StatusOK && r.status != http.StatusCreated {
		s.t.Fatalf("upload: HTTP %d %v", r.status, r.body)
	}
	reused, _ := r.body["reused"].(bool)
	return str(r.body, "contentBlobId"), reused
}

// steps13to18: document, unique content blob, version 1, two cases, represents the building.
func (s *scenario) steps13to18() {
	content := "%PDF plan de bâtiment " + s.token
	blob, _ := s.upload(content)
	doc := s.ok("POST", "/api/documents", map[string]any{"documentTypeCode": "PLAN", "title": "Plan de bâtiment " + s.token, "contentBlobId": blob})
	s.document = str(doc, "document", "subjectRef", "id")
	versions := s.ok("GET", "/api/documents/"+s.document+"/versions", nil)
	if len(list(versions, "versions")) != 1 {
		s.t.Fatalf("step 15: one version: %v", versions)
	}
	again, reused := s.upload(content)
	if again != blob || !reused {
		s.t.Fatalf("step 14: identical bytes reuse the content blob (%s vs %s, reused=%v)", again, blob, reused)
	}
	s.link(s.caseA, s.document, "CASE_HAS_DOCUMENT")
	s.caseB = str(s.ok("POST", "/api/cases", map[string]any{"caseTypeCode": "GENERIC_REQUEST", "title": "Affaire B " + s.token}), "case", "subjectRef", "id")
	s.link(s.caseB, s.document, "CASE_HAS_DOCUMENT")
	s.link(s.document, s.building, "DOCUMENT_REPRESENTS_THING")
	// The same document in two cases (v2 §20): GetDocument returns both incoming edges (GLD-006).
	holders := 0
	for _, r := range list(s.ok("GET", "/api/documents/"+s.document+"?includeRelationships=true", nil), "relationships") {
		if str(r, "relationshipType", "code") == "CASE_HAS_DOCUMENT" {
			holders++
		}
	}
	if holders != 2 {
		s.t.Fatalf("step 18: the document lists the 2 cases holding it, got %d", holders)
	}
}

// steps19to21: a follow-up citing the document, validated then immutable.
func (s *scenario) steps19to21() {
	e := s.ok("POST", "/api/cases/"+s.caseA+"/timeline", map[string]any{
		"entryType": "TIMELINE_ENTRY_TYPE_OPINION", "title": "Préavis", "body": "Préavis favorable sous conditions",
	})
	s.entry = str(e, "entry", "id")
	s.ok("POST", "/api/timeline-entries/"+s.entry+"/documents", map[string]any{"documentId": s.document})
	v := s.ok("POST", "/api/timeline-entries/"+s.entry+"/validate", map[string]any{})
	if str(v, "entry", "status") != "TIMELINE_ENTRY_STATUS_VALIDATED" || str(list(v, "entry", "documents")[0], "documentVersionId") == "" {
		s.t.Fatalf("step 21: validated with the document version pinned: %v", v)
	}
	s.fails(codeFailedPrecondition, "PATCH", "/api/timeline-entries/"+s.entry, map[string]any{"entryType": "TIMELINE_ENTRY_TYPE_OPINION", "body": "réécrit"})
}

// steps22to23: tasks, and a reassignment kept as history.
func (s *scenario) steps22to23() {
	task := func(title string, assignee map[string]any) string {
		body := map[string]any{"taskTypeCode": "DOCUMENT_CHECK", "title": title}
		for k, v := range assignee {
			body[k] = v
		}
		return str(s.ok("POST", "/api/cases/"+s.caseA+"/tasks", body), "task", "id")
	}
	s.taskA = task("Contrôler le dossier", map[string]any{"assigneeUserId": s.userID})
	s.taskB = task("Vérifier les plans", map[string]any{"assigneeOrgUnitId": s.unitA})
	s.ok("POST", "/api/tasks/"+s.taskB+"/assign", map[string]any{"assigneeOrgUnitId": s.unitB, "reason": "compétence du service du feu"})
	history := s.ok("GET", "/api/tasks/"+s.taskB, nil)
	if len(list(history, "task", "assignments")) != 2 {
		s.t.Fatalf("step 23: the reassignment is kept as history: %v", history)
	}
}

// steps24to25: a circulation to the two units, answers recorded in the timeline.
func (s *scenario) steps24to25() {
	c := s.ok("POST", "/api/cases/"+s.caseA+"/circulations", map[string]any{
		"title": "Préavis des services", "recipients": []map[string]any{{"assigneeOrgUnitId": s.unitA}, {"assigneeOrgUnitId": s.unitB}},
	})
	s.circulationID = str(c, "circulation", "id")
	for _, rec := range list(c, "circulation", "recipients") {
		s.ok("POST", "/api/circulation-recipients/"+str(rec, "id")+"/respond", map[string]any{"response": "CIRCULATION_RESPONSE_FAVORABLE", "text": "Sans remarque"})
	}
	done := s.ok("GET", "/api/circulations/"+s.circulationID, nil)
	if str(done, "circulation", "status") != "CIRCULATION_STATUS_COMPLETED" {
		s.t.Fatalf("step 25: the circulation completes: %v", done)
	}
	responses := s.ok("GET", "/api/cases/"+s.caseA+"/timeline?entryTypes=TIMELINE_ENTRY_TYPE_RESPONSE", nil)
	if len(list(responses, "entries")) != 2 {
		s.t.Fatalf("step 25: each answer is a timeline entry: %v", responses)
	}
}

// step28: close the case once its tasks are done (closing earlier is refused).
func (s *scenario) step28() {
	closing := map[string]any{"targetStatus": "CASE_STATUS_CLOSED", "reason": "Permis délivré"}
	s.fails(codeFailedPrecondition, "POST", "/api/cases/"+s.caseA+"/transition", closing)
	for _, id := range []string{s.taskA, s.taskB} {
		s.ok("POST", "/api/tasks/"+id+"/complete", map[string]any{"note": "fait"})
	}
	closed := s.ok("POST", "/api/cases/"+s.caseA+"/transition", closing)
	if str(closed, "case", "status") != "CASE_STATUS_CLOSED" {
		s.t.Fatalf("step 28: closed: %v", closed)
	}
}

// step29: a closed case refuses every change.
func (s *scenario) step29() {
	s.fails(codeFailedPrecondition, "PATCH", "/api/cases/"+s.caseA, map[string]any{"title": "Réécrit"})
	s.fails(codeFailedPrecondition, "POST", "/api/cases/"+s.caseA+"/timeline", map[string]any{"entryType": "TIMELINE_ENTRY_TYPE_COMMENT", "body": "trop tard"})
	s.fails(codeFailedPrecondition, "POST", "/api/cases/"+s.caseA+"/tasks", map[string]any{"taskTypeCode": "OTHER", "title": "trop tard"})
	s.fails(codeFailedPrecondition, "POST", "/api/tasks/"+s.taskA+"/reopen", map[string]any{"reason": "oups"})
	s.fails(codeFailedPrecondition, "POST", "/api/cases/"+s.caseA+"/circulations", map[string]any{
		"title": "trop tard", "recipients": []map[string]any{{"assigneeOrgUnitId": s.unitA}},
	})
}

// step30: the case audit trail holds the whole history.
func (s *scenario) step30() {
	audit := s.ok("GET", "/api/subjects/"+s.caseA+"/audit?pageSize=200", nil)
	seen := map[string]bool{}
	for _, ev := range list(audit, "events") {
		seen[str(ev, "eventType")] = true
	}
	for _, want := range []string{
		"CASE_CREATED", "RELATIONSHIP_LINKED", "TIMELINE_ENTRY_ADDED", "TIMELINE_DOCUMENT_LINKED", "TIMELINE_ENTRY_VALIDATED",
		"TASK_CREATED", "TASK_ASSIGNED", "TASK_COMPLETED", "CIRCULATION_CREATED", "CIRCULATION_RESPONDED",
		"CIRCULATION_COMPLETED", "CASE_STATUS_CHANGED",
	} {
		if !seen[want] {
			s.t.Errorf("step 30: the case audit misses %s (has %v)", want, seen)
		}
	}
}

// step31 exports the closed case (GLD-029): queued over REST, built by the
// worker, listed, then downloaded as a ZIP holding the manifest and the bytes
// of the case documents; another user neither sees nor downloads it.
func (s *scenario) step31() {
	id := str(s.ok("POST", "/api/cases/"+s.caseA+"/exports", map[string]any{"reason": "scénario v2"}), "export", "id")
	// Other test packages share the queue: drain it until this export is built.
	built := ""
	for range 20 {
		if built = str(s.ok("GET", "/api/case-exports/"+id, nil), "export", "status"); built == "CASE_EXPORT_STATUS_DONE" {
			break
		}
		if processed, err := s.adminApp.exports.ProcessNext(context.Background()); err != nil || !processed {
			s.t.Fatalf("step 31: the worker builds the export: %v (%v)", processed, err)
		}
	}
	if built != "CASE_EXPORT_STATUS_DONE" {
		s.t.Fatalf("step 31: export status %s", built)
	}
	if got := list(s.ok("GET", "/api/cases/"+s.caseA+"/exports", nil), "exports"); len(got) != 1 {
		s.t.Fatalf("step 31: the case lists its export: %v", got)
	}
	s.fails(codeNotFound, "GET", missing("/api/case-exports"), nil)
	s.expect(s.call(s.writer, writerToken, "GET", "/api/case-exports/"+id, nil), codeNotFound, "step 31: another user's export")

	status, _ := s.download(s.writer, writerToken, "/api/case-exports/"+id+"/content")
	if status != http.StatusNotFound {
		s.t.Fatalf("step 31: another user downloads the archive: HTTP %d", status)
	}
	status, raw := s.download(s.admin, adminToken, "/api/case-exports/"+id+"/content")
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if status != http.StatusOK || err != nil {
		s.t.Fatalf("step 31: download the archive: HTTP %d (%v)", status, err)
	}
	names := map[string]bool{}
	blobs := 0
	for _, f := range zr.File {
		names[f.Name] = true
		if strings.HasPrefix(f.Name, "blobs/") {
			blobs++
		}
	}
	if !names["manifest.json"] || blobs == 0 {
		s.t.Fatalf("step 31: the archive holds the manifest and the document bytes: %v", names)
	}
}

// download GETs path from srv with token and returns the status and raw body.
func (e *e2e) download(srv *httptest.Server, token, path string) (int, []byte) {
	e.t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	if err != nil {
		e.t.Fatalf("request %s: %v", path, err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

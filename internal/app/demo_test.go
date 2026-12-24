package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/coretest"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/demodata"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/envconf"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/ooxml"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/outbox"
)

// TestDemoSeed generates the small demo profile in every language, each in a
// brand-new database, as the runtime role (GLD-079): every request of the
// generator must pass the API's validation and authorization. A second run on
// the same database is refused.
func TestDemoSeed(t *testing.T) {
	adminDSN := coretest.TestDatabaseURL(t, "demo-seed test")
	for _, lang := range demodata.Languages() {
		t.Run(lang, func(t *testing.T) {
			ownerDSN := freshDatabase(t, adminDSN)
			cfg := e2eBlobStore(t)
			cfg.DB.URL, cfg.DB.Migrate = runtimeDatabaseURL(t, ownerDSN), migrateVerify
			cfg.Demo.ownerURL = ownerDSN
			cfg.DB.MaxConnections, cfg.HTTP.RequestTimeout, cfg.Storage.MaxUploadBytes, cfg.HTTP.ShutdownPeriod = 4, 10*time.Second, 1<<20, time.Second
			quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
			demoCfg := cfg
			demoCfg.Auth.Mode = envconf.AuthModeDemo
			if _, err := newApplication(t.Context(), demoCfg, quiet); !errors.Is(err, demodata.ErrNotDemoDatabase) {
				t.Fatalf("the demo mode must refuse a database demo-seed did not generate, got %v", err)
			}

			report, err := runDemoSeed(t.Context(), cfg, demodata.Options{Profile: demodata.ProfileSmall, Language: lang}, quiet)
			if err != nil {
				t.Fatalf("demo-seed: %v", err)
			}
			if report.Counts["cases"] != 13 || report.Counts["users"] != len(demodata.Users()) {
				t.Errorf("counts: %v", report.Counts)
			}
			checkDemoDatabase(t, ownerDSN, lang, report.Counts["documents"])
			checkStoryDates(t, ownerDSN)
			checkDemoMode(t, demoCfg, lang, ownerDSN)
			checkSubscriptionStory(t, ownerDSN)

			if _, err := runDemoSeed(t.Context(), cfg, demodata.Options{Profile: demodata.ProfileSmall, Language: lang}, quiet); !errors.Is(err, demodata.ErrNotBrandNew) {
				t.Errorf("a second run must be refused, got %v", err)
			}
		})
	}
}

// TestDemoSeedBackground generates profile demo with a capped background
// (two cases per case type) and checks it: each background case is filed in
// its type's namespace above the stories' numbers, with its requester, the
// things are of every kind, and the due list still holds the two cases of §4.5.
func TestDemoSeedBackground(t *testing.T) {
	const perType = 2
	adminDSN := coretest.TestDatabaseURL(t, "demo-seed test")
	ownerDSN := freshDatabase(t, adminDSN)
	cfg := e2eBlobStore(t)
	cfg.DB.URL, cfg.DB.Migrate = runtimeDatabaseURL(t, ownerDSN), migrateVerify
	cfg.Demo.ownerURL = ownerDSN
	cfg.DB.MaxConnections, cfg.HTTP.RequestTimeout, cfg.Storage.MaxUploadBytes, cfg.HTTP.ShutdownPeriod = 4, 10*time.Second, 1<<20, time.Second
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	opts := demodata.Options{Profile: demodata.ProfileDemo, Language: "en", BackgroundLimit: perType}
	report, err := runDemoSeed(t.Context(), cfg, opts, quiet)
	if err != nil {
		t.Fatalf("demo-seed: %v", err)
	}
	if want := 13 + 9*perType; report.Counts["cases"] != want || report.Profile != demodata.ProfileDemo {
		t.Errorf("profile %s, %d cases, want %d", report.Profile, report.Counts["cases"], want)
	}
	pool, err := pgxpool.New(t.Context(), ownerDSN)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	var namespaces string
	var background, withRequester, lines, polygons int
	err = pool.QueryRow(t.Context(), `
		WITH bg AS (SELECT s.id, s.business_ref_namespace AS ns FROM subject_ref s
		             WHERE s.kind = 'CASE' AND split_part(s.business_ref, '-', 2)::int >= 151)
		SELECT (SELECT string_agg(DISTINCT ns, ',' ORDER BY ns) FROM bg),
		       (SELECT count(*) FROM bg),
		       (SELECT count(DISTINCT r.source_subject_id) FROM subject_relationship r JOIN bg ON bg.id = r.source_subject_id
		          JOIN relationship_type rt ON rt.id = r.relationship_type_id WHERE rt.code = 'CASE_HAS_ACTOR_REQUESTER'),
		       (SELECT count(*) FROM thing WHERE GeometryType(geom) = 'LINESTRING'),
		       (SELECT count(*) FROM thing WHERE GeometryType(geom) = 'POLYGON')`).Scan(&namespaces, &background, &withRequester, &lines, &polygons)
	if err != nil {
		t.Fatalf("read the background: %v", err)
	}
	if namespaces != "ABA,GEN,ODP,OPC,OPP,PLA,REC,SIG,SUB" || background != 9*perType || withRequester != background || lines == 0 || polygons == 0 {
		t.Errorf("background: namespaces=%q cases=%d with requester=%d streets=%d parcels=%d", namespaces, background, withRequester, lines, polygons)
	}
	checkDisposalStory(t, pool)
}

// checkDemoMode serves the generated demo in demo mode: GET /config lists the
// demo users with their public tokens, each token signs in as its user, and
// only Alice is an administrator (GLD-085); the MCP endpoint is enabled and
// checked (GLD-097).
func checkDemoMode(t *testing.T, cfg serverConfig, lang, ownerDSN string) {
	t.Helper()
	cfg.Demo.MCPEnabled = true
	app, err := newApplication(t.Context(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("demo mode on the generated demo: %v", err)
	}
	srv := httptest.NewServer(app.handler)
	defer func() { srv.Close(); app.close() }()
	e := &e2e{t: t}
	config := e.call(srv, "", "GET", "/config", nil)
	if str(config.body, "authMode") != envconf.AuthModeDemo || str(config.body, "demo", "language") != lang {
		t.Fatalf("/config in demo mode: %v", config.body)
	}
	users := list(config.body, "demo", "users")
	if len(users) != len(demodata.Users()) {
		t.Fatalf("/config lists %d demo users", len(users))
	}
	for _, u := range users {
		me := e.call(srv, str(u, "token"), "GET", "/api/me", nil)
		admin, _ := me.body["user"].(map[string]any)["isAdmin"].(bool)
		if me.status != 200 || str(me.body, "user", "id") != str(u, "id") || admin != (str(u, "key") == "alice") {
			t.Errorf("sign in as %s: HTTP %d %v", str(u, "key"), me.status, me.body)
		}
	}
	e.expect(e.call(srv, "not-a-demo-token", "GET", "/api/me", nil), codeUnauthenticated, "an unknown token")
	checkDemoCitizens(t, e, srv, list(config.body, "demo", "citizens"))
	checkStoryRights(t, e, srv, ownerDSN)
	checkMCP(t, srv, ownerDSN)
	checkLetterStory(t, e, srv, ownerDSN)
}

// checkDemoCitizens checks the citizens of the portal (GLD-086): /config lists
// them apart from the employees, their token opens the portal only, Mme Keller
// sees her closed report with what Chloé shared, and M. Tutu his four
// requests, the bench awaiting his answer, which he gives, and the report he
// filed online (GLD-101), which he withdraws.
func checkDemoCitizens(t *testing.T, e *e2e, srv *httptest.Server, citizens []any) {
	t.Helper()
	tokens := map[string]string{}
	for _, c := range citizens {
		tokens[str(c, "key")] = str(c, "token")
	}
	if len(citizens) != len(demodata.Citizens()) || tokens["keller"] == "" || tokens["tutu"] == "" {
		t.Fatalf("/config lists the citizens %v", citizens)
	}
	e.expect(e.call(srv, tokens["keller"], "GET", "/api/me", nil), codePermissionDenied, "a citizen is no employee")
	e.expect(e.call(srv, demodata.PublicToken("chloe"), "GET", "/api/portal/requests", nil), codePermissionDenied, "an employee is no citizen")
	if me := e.call(srv, tokens["keller"], "GET", "/api/portal/me", nil); str(me.body, "profile", "displayName") != "Sofia Keller" {
		t.Errorf("Mme Keller's profile: HTTP %d %v", me.status, me.body)
	}
	keller := list(e.call(srv, tokens["keller"], "GET", "/api/portal/requests", nil).body, "requests")
	if len(keller) != 1 || str(keller[0], "status") != "CASE_STATUS_CLOSED" {
		t.Fatalf("Mme Keller's requests: %v", keller)
	}
	detail := e.call(srv, tokens["keller"], "GET", "/api/portal/requests/"+str(keller[0], "caseId"), nil).body
	if n := len(list(detail, "detail", "entries")); n != 2 || len(list(detail, "detail", "documents")) != 0 {
		t.Errorf("Mme Keller sees %d entries and %v (want the 2 shared entries, no document)", n, list(detail, "detail", "documents"))
	}
	var bench map[string]any
	tutu := list(e.call(srv, tokens["tutu"], "GET", "/api/portal/requests", nil).body, "requests")
	for _, r := range tutu {
		if n, _ := r.(map[string]any)["awaitingAnswer"].(float64); n == 1 {
			bench, _ = r.(map[string]any)
		}
	}
	if len(tutu) != 4 || bench == nil {
		t.Fatalf("M. Tutu's requests (4, the bench awaiting his answer): %v", tutu)
	}
	path := "/api/portal/requests/" + str(bench, "caseId")
	var asked string
	for _, entry := range list(e.call(srv, tokens["tutu"], "GET", path, nil).body, "detail", "entries") {
		if answerable, _ := entry.(map[string]any)["answerable"].(bool); answerable {
			asked = str(entry, "id")
		}
	}
	answer := e.call(srv, tokens["tutu"], "POST", path+"/answers", map[string]any{"requestEntryId": asked, "text": "Near the fountain, please."})
	if asked == "" || answer.status != 200 {
		t.Errorf("M. Tutu answers the request %q: HTTP %d %v", asked, answer.status, answer.body)
	}
	checkOnlineReport(t, e, srv, tokens["tutu"], tutu)
	checkCitizenNotifications(t, e, srv, tokens["tutu"])
}

// checkCitizenNotifications checks the citizen's side of the notifications
// (GLD-102): its list, read marks and its two categories, never an
// employee's.
func checkCitizenNotifications(t *testing.T, e *e2e, srv *httptest.Server, token string) {
	t.Helper()
	if r := e.call(srv, token, "GET", "/api/portal/notifications?unreadOnly=true", nil); r.status != 200 {
		t.Errorf("the citizen's notifications: HTTP %d %v", r.status, r.body)
	}
	if r := e.call(srv, token, "POST", "/api/portal/notifications:read", map[string]any{"all": true}); r.status != 200 || r.body["unreadCount"] != nil {
		t.Errorf("mark all read: HTTP %d %v", r.status, r.body)
	}
	prefs := e.call(srv, token, "PATCH", "/api/portal/notification-preferences", map[string]any{
		"preferences": []map[string]any{{"category": "NOTIFICATION_CATEGORY_SHARE", "email": false}},
	})
	if got := list(prefs.body, "preferences"); prefs.status != 200 || len(got) != 2 || got[0].(map[string]any)["email"] != nil {
		t.Errorf("the citizen's two categories, shares no longer mailed: HTTP %d %v", prefs.status, prefs.body)
	}
	refused := e.call(srv, token, "PATCH", "/api/portal/notification-preferences", map[string]any{
		"preferences": []map[string]any{{"category": "NOTIFICATION_CATEGORY_TASK_MINE", "email": false}},
	})
	e.expect(refused, codeInvalidArgument, "an employee's category is not a citizen's")
	e.expect(e.call(srv, token, "GET", "/api/notifications", nil), codePermissionDenied, "a citizen never reaches the employees' notifications")
}

// checkOnlineReport checks the online counter of the demo (§4.13, GLD-101):
// two kinds of request, the generic one last; M. Tutu's report filed online
// with its acknowledgement, waiting in the « my tasks » of Chloé (Voirie);
// he withdraws it.
func checkOnlineReport(t *testing.T, e *e2e, srv *httptest.Server, token string, requests []any) {
	t.Helper()
	types := list(e.call(srv, token, "GET", "/api/portal/case-types", nil).body, "caseTypes")
	if len(types) != 2 || str(types[0], "code") != "CITIZEN_REPORT" || str(types[1], "code") != "GENERIC_REQUEST" || str(types[0], "help") == "" {
		t.Errorf("the kinds of request offered online: %v", types)
	}
	var online map[string]any
	for _, r := range requests {
		if w, _ := r.(map[string]any)["withdrawable"].(bool); w {
			online, _ = r.(map[string]any)
		}
	}
	if online == nil || str(online, "businessRefNamespace") != "SIG" || str(online, "status") != "CASE_STATUS_OPEN" {
		t.Fatalf("M. Tutu's report filed online, still withdrawable: %v", requests)
	}
	path := "/api/portal/requests/" + str(online, "caseId")
	entries := list(e.call(srv, token, "GET", path, nil).body, "detail", "entries")
	if len(entries) != 2 || !isTrue(entries[0], "filing") || !isTrue(entries[1], "acknowledgement") {
		t.Errorf("the filing and its acknowledgement: %v", entries)
	}
	triage := false
	for _, task := range list(e.call(srv, demodata.PublicToken("chloe"), "GET", "/api/tasks/mine?includeUnits=true", nil).body, "tasks") {
		triage = triage || (str(task, "caseId") == str(online, "caseId") && str(task, "origin") == "TASK_ORIGIN_PORTAL")
	}
	if !triage {
		t.Error("the triage task of the report waits in Chloé's tasks (her unit)")
	}
	withdrawn := e.call(srv, token, "POST", path+"/withdraw", map[string]any{"reason": "Already fixed this morning."})
	if withdrawn.status != 200 || str(withdrawn.body, "detail", "request", "status") != "CASE_STATUS_CLOSED" {
		t.Errorf("M. Tutu withdraws his report: HTTP %d %v", withdrawn.status, withdrawn.body)
	}
}

// isTrue tells whether the JSON object v has field set to true.
func isTrue(v any, field string) bool {
	b, _ := v.(map[string]any)[field].(bool)
	return b
}

// checkStoryRights checks the rights the demo script shows (§4.3, §4.4):
// Félix does not see the restricted police note Chloé sees, Bruno cannot
// open the confidential subsidy Emma handles.
func checkStoryRights(t *testing.T, e *e2e, srv *httptest.Server, ownerDSN string) {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), ownerDSN)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	caseID := func(namespace, ref string) string {
		var id string
		if err := pool.QueryRow(t.Context(), `SELECT id::text FROM subject_ref WHERE business_ref_namespace = $1 AND business_ref = $2`, namespace, ref).Scan(&id); err != nil {
			t.Fatalf("case %s %s: %v", namespace, ref, err)
		}
		return id
	}
	restricted := func(token, complaint string) int {
		r := e.call(srv, token, "GET", "/api/cases/"+complaint+"/timeline", nil)
		n := 0
		for _, entry := range list(r.body, "entries") {
			if str(entry, "visibility") == "TIMELINE_VISIBILITY_RESTRICTED" {
				n++
			}
		}
		return n
	}
	complaint := caseID("PLA", "2025-000118")
	if chloe, felix := restricted(demodata.PublicToken("chloe"), complaint), restricted(demodata.PublicToken("felix"), complaint); chloe != 1 || felix != 0 {
		t.Errorf("the police note: Chloé sees %d, Félix sees %d (want 1 and 0)", chloe, felix)
	}
	subsidy := caseID("SUB", "2025-000009")
	if r := e.call(srv, demodata.PublicToken("emma"), "GET", "/api/cases/"+subsidy, nil); r.status != 200 {
		t.Errorf("Emma opens the subsidy: HTTP %d", r.status)
	}
	if r := e.call(srv, demodata.PublicToken("bruno"), "GET", "/api/cases/"+subsidy, nil); r.status/100 == 2 {
		t.Error("Bruno must not open the confidential subsidy")
	}
	// « Mon tableau de bord » (GLD-088): Bruno's cases are the permit and the
	// opposition he worked on, most recent first, never the subsidy.
	var refs []string
	for _, c := range list(e.call(srv, demodata.PublicToken("bruno"), "GET", "/api/cases/search?myActivity=true", nil).body, "cases") {
		refs = append(refs, str(c, "subjectRef", "businessRef"))
	}
	if !slices.Contains(refs, "2025-000031") || slices.Contains(refs, "2025-000009") {
		t.Errorf("Bruno's dashboard lists the permit, never the subsidy: %v", refs)
	}
}

// checkLetterStory checks the letter template of the demo (§4.9, GLD-120):
// Hugo alone prepares templates, and the letter he produces on the cedar's
// case is complete, both trees listed and the invented values gone.
func checkLetterStory(t *testing.T, e *e2e, srv *httptest.Server, ownerDSN string) {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), ownerDSN)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	var cedar string
	if err := pool.QueryRow(t.Context(), `SELECT id::text FROM subject_ref WHERE business_ref_namespace = 'ABA' AND business_ref LIKE '%-000012'`).Scan(&cedar); err != nil {
		t.Fatalf("the cedar's case: %v", err)
	}
	hugo := demodata.PublicToken("hugo")
	templates := list(e.call(srv, hugo, "GET", "/api/letter-templates?caseTypeCode=TREE_FELLING", nil).body, "templates")
	if len(templates) != 1 || len(list(templates[0], "currentVersion", "fieldCodes")) < 10 {
		t.Fatalf("the letter template of the tree felling cases: %v", templates)
	}
	id := str(templates[0], "id")
	if r := e.call(srv, hugo, "POST", "/api/letter-outlines", map[string]any{"templateId": id}); r.status != 200 {
		t.Errorf("Hugo opens his template: HTTP %d %v", r.status, r.body)
	}
	e.expect(e.call(srv, demodata.PublicToken("bruno"), "POST", "/api/letter-outlines", map[string]any{"templateId": id}), codePermissionDenied, "Bruno is no template manager")
	letter := e.call(srv, hugo, "POST", "/api/cases/"+cedar+"/letters", map[string]any{"templateId": id})
	if letter.status != 200 || len(list(letter.body, "notices")) != 0 {
		t.Fatalf("produce the letter: HTTP %d %v", letter.status, letter.body)
	}
	text := letterTextOf(t, srv, hugo, str(letter.body, "document", "subjectRef", "id"))
	var trees []string
	rows, err := pool.Query(t.Context(), `SELECT t.name FROM subject_relationship r JOIN thing t ON t.id = r.target_subject_id WHERE r.source_subject_id = $1`, cedar)
	if err == nil {
		trees, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	if err != nil || len(trees) != 2 {
		t.Fatalf("the trees of the case: %v (%v)", trees, err)
	}
	for _, want := range append(trees, "Isabelle Rey", "Chemin des Rosiers 8", "1000 Goéland-sur-Lac", "Hugo Delessert") {
		if !strings.Contains(text, want) {
			t.Errorf("the letter lacks %q: %s", want, text)
		}
	}
	for _, invented := range []string{"Exemple", "Fictif", "2030", "fontaine", "fountain", "Brunnen"} {
		if strings.Contains(text, invented) {
			t.Errorf("the letter still holds the invented %q: %s", invented, text)
		}
	}
}

// letterTextOf downloads a Word document and returns its text, a paragraph a line.
func letterTextOf(t *testing.T, srv *httptest.Server, token, documentID string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/documents/"+documentID+"/content", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	docx, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := ooxml.Open(docx)
	if err != nil {
		t.Fatalf("the letter of document %q (HTTP %d): %v", documentID, resp.StatusCode, err)
	}
	outline, err := pkg.Outline(ooxml.DocumentPart)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for _, p := range outline.Paragraphs {
		text.WriteString(p.Text + "\n")
	}
	return text.String()
}

// checkStoryDates checks the re-dated history: each case opens and closes on
// its story days with the reference its story gives, the audit follows, the
// reference counters continue after them, and the audit is immutable again.
func checkStoryDates(t *testing.T, dsn string) {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	rows, err := pool.Query(t.Context(), `
		SELECT s.business_ref_namespace || ' ' || s.business_ref,
		       to_char(c.opened_at AT TIME ZONE 'Europe/Zurich', 'YYYY-MM-DD'),
		       to_char(c.closed_at AT TIME ZONE 'Europe/Zurich', 'YYYY-MM-DD'),
		       (SELECT to_char(min(a.occurred_at) AT TIME ZONE 'Europe/Zurich', 'YYYY-MM-DD') FROM audit_event a WHERE a.subject_id = c.id)
		  FROM case_file c JOIN subject_ref s ON s.id = c.id WHERE c.closed_at IS NOT NULL ORDER BY 1`)
	if err != nil {
		t.Fatalf("read the cases: %v", err)
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (string, error) {
		var ref, opened, closed, audited string
		err := row.Scan(&ref, &opened, &closed, &audited)
		return ref + " " + opened + " " + closed + " " + audited, err
	})
	want := []string{
		"OPC 2025-000031 2025-03-03 2025-05-21 2025-03-03",
		"OPP 2025-000007 2025-04-11 2025-05-21 2025-04-11",
		"PLA 2024-000052 2024-06-03 2024-06-27 2024-06-03",
		"PLA 2025-000118 2025-09-15 2025-11-25 2025-09-15",
		"REC 2014-000023 2014-03-10 2015-01-15 2014-03-10",
		"REC 2014-000031 2014-05-05 2015-02-03 2014-05-05",
		"SIG 2026-000014 2026-02-09 2026-02-13 2026-02-09",
		"SUB 2025-000009 2025-08-18 2025-11-12 2025-08-18",
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("story dates: %v (%v), want %v", got, err, want)
	}
	var next int64
	if err := pool.QueryRow(t.Context(), `SELECT last_value FROM business_ref_counter WHERE namespace = 'OPC' AND period = '2025'`).Scan(&next); err != nil || next != 31 {
		t.Errorf("the OPC 2025 counter continues after the stories: %d (%v)", next, err)
	}
	checkDisposalStory(t, pool)
	checkAccessStory(t, pool)
	if _, err := pool.Exec(t.Context(), `UPDATE audit_event SET occurred_at = now()`); err == nil {
		t.Error("the audit must be immutable again after the re-dating")
	}
}

// checkDisposalStory checks §4.5 and §4.4: both 2014 sign cases are due
// (closed in 2015, destroyed after 10 years), the Garage du Port one under a
// legal hold, and Emma's read of the confidential subsidy is audited.
func checkDisposalStory(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	var due, held, sensitive int
	err := pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM subject_retention r WHERE r.ended_at IS NULL AND r.until_on <= current_date),
		       (SELECT count(*) FROM retention_hold h WHERE h.released_at IS NULL),
		       (SELECT count(*) FROM access_audit_event a WHERE a.action = 'READ' AND a.outcome = 'GRANTED' AND a.confidentiality_level >= 2)`).Scan(&due, &held, &sensitive)
	if err != nil || due != 2 || held != 1 || sensitive < 1 {
		t.Errorf("disposal story: due=%d held=%d sensitive reads=%d (%v)", due, held, sensitive, err)
	}
}

// checkAccessStory checks the consultations of the stories (GLD-089): each one
// is recorded at its story day, a read repeated months apart is not merged,
// and the two refusals of the script are there: Bruno's read of the
// confidential subsidy and Félix's attempt to close the complaint.
func checkAccessStory(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	rows, err := pool.Query(t.Context(), `
		SELECT u.display_name || ' ' || a.action || ' ' || a.outcome || ' ' || sr.business_ref_namespace || ' ' || sr.business_ref
		       || ' ' || to_char(a.occurred_at AT TIME ZONE 'Europe/Zurich', 'YYYY-MM-DD')
		  FROM access_audit_event a
		  JOIN subject_ref sr ON sr.id = a.subject_id
		  JOIN app_user u ON u.user_id = a.user_id
		 WHERE a.outcome = 'DENIED' AND a.occurred_at < '2026-06-01'
		 ORDER BY a.occurred_at`)
	if err != nil {
		t.Fatalf("read the refusals: %v", err)
	}
	refusals, err := pgx.CollectRows(rows, pgx.RowTo[string])
	want := []string{
		"Félix Morel WRITE_DENIED DENIED PLA 2025-000118 2025-09-26",
		"Bruno Favre READ DENIED SUB 2025-000009 2025-10-06",
	}
	if err != nil || !slices.Equal(refusals, want) {
		t.Errorf("story refusals: %v (%v), want %v", refusals, err, want)
	}
	var hugoReads, downloads int
	err = pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM access_audit_event a JOIN subject_ref sr ON sr.id = a.subject_id
		         WHERE a.action = 'READ' AND sr.business_ref = '2025-000031' AND sr.business_ref_namespace = 'OPC'
		           AND a.user_id = (SELECT user_id FROM app_user WHERE display_name = 'Hugo Delessert')),
		       (SELECT count(*) FROM access_audit_event a WHERE a.action = 'DOWNLOAD' AND a.outcome = 'GRANTED')`).Scan(&hugoReads, &downloads)
	if err != nil || hugoReads != 2 || downloads < 10 {
		t.Errorf("consultations: Hugo read the permit %d times (want 2), %d downloads (%v)", hugoReads, downloads, err)
	}
}

// checkDemoDatabase reads back what the generator wrote.
func checkDemoDatabase(t *testing.T, dsn, lang string, documents int) {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	var closed, versions, admins, records int
	var namespaces string
	row := pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM case_file WHERE closed_at IS NOT NULL),
		       (SELECT count(*) FROM document_version),
		       (SELECT count(*) FROM app_user_role WHERE role_code = 'ADMIN' AND revoked_at IS NULL),
		       (SELECT count(*) FROM app_user_role WHERE role_code = 'RECORDS_MANAGER' AND revoked_at IS NULL),
		       (SELECT string_agg(DISTINCT s.business_ref_namespace, ',' ORDER BY s.business_ref_namespace)
		          FROM subject_ref s WHERE s.kind = 'CASE')`)
	if err := row.Scan(&closed, &versions, &admins, &records, &namespaces); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if closed != 8 || admins != 1 || records != 1 || namespaces != "ABA,ODP,OPC,OPP,PLA,REC,SIG,SUB" {
		t.Errorf("closed=%d admins=%d records=%d namespaces=%q", closed, admins, records, namespaces)
	}
	if versions != documents+1 { // the plan has two versions
		t.Errorf("document versions: %d", versions)
	}
	var label string
	if err := pool.QueryRow(t.Context(), `SELECT label FROM case_type WHERE code = 'CITIZEN_REPORT'`).Scan(&label); err != nil {
		t.Fatalf("read case type: %v", err)
	}
	if want := map[string]string{"fr": "Signalement citoyen", "en": "Citizen report", "de": "Meldung aus der Bevölkerung"}[lang]; label != want {
		t.Errorf("case type label in %s: %q", lang, label)
	}
	// The seeded catalogues follow the demo language (GLD-092).
	var role, taskType string
	if err := pool.QueryRow(t.Context(), `SELECT (SELECT role_label FROM relationship_type WHERE code = 'CASE_HAS_ACTOR_REQUESTER'),
		       (SELECT label FROM task_type WHERE code = 'SITE_VISIT')`).Scan(&role, &taskType); err != nil {
		t.Fatalf("read seeded labels: %v", err)
	}
	if want := map[string]string{"fr": "Requérant Visite sur place", "en": "Applicant Site visit", "de": "Gesuchsteller Augenschein"}[lang]; role+" "+taskType != want {
		t.Errorf("seeded labels in %s: %q %q", lang, role, taskType)
	}
	checkOngoingWork(t, pool)
}

// checkOngoingWork checks the work in progress on the generation day
// (DEMO_SCRIPT §4.8 to §4.13, GLD-092, GLD-101): six open cases opened within
// the last three weeks (one filed online), and tasks in every state the dashboard shows, the circulation
// of the chalet overdue for the parks unit; two security groups, each granted
// on one case (the documents filed there inherit the grant).
func checkOngoingWork(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	var open, recent, overdue, inProgress, unitTasks, cancelled, reopened, groups, groupGrants int
	err := pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM case_file WHERE closed_at IS NULL),
		       (SELECT count(*) FROM case_file WHERE closed_at IS NULL AND opened_at > now() - interval '22 days'),
		       (SELECT count(*) FROM case_task WHERE status IN (1, 2) AND due_at < now()),
		       (SELECT count(*) FROM case_task WHERE status = 2),
		       (SELECT count(*) FROM case_task WHERE status IN (1, 2) AND assignee_org_unit_id IS NOT NULL),
		       (SELECT count(*) FROM case_task WHERE status = 4),
		       (SELECT count(*) FROM audit_event WHERE event_type = 'TASK_REOPENED'),
		       (SELECT count(*) FROM security_group),
		       (SELECT count(*) FROM access_grant g JOIN subject_ref s ON s.id = g.subject_id WHERE g.grantee_kind = 'GROUP' AND g.revoked_at IS NULL AND s.kind = 'CASE')`).Scan(
		&open, &recent, &overdue, &inProgress, &unitTasks, &cancelled, &reopened, &groups, &groupGrants)
	if err != nil {
		t.Fatalf("read the ongoing work: %v", err)
	}
	if open != 6 || recent != 6 || overdue < 1 || inProgress < 2 || unitTasks < 2 || cancelled != 1 || reopened != 1 || groups != 2 || groupGrants != 2 {
		t.Errorf("ongoing work: open=%d recent=%d overdue=%d in progress=%d unit tasks=%d cancelled=%d reopened=%d groups=%d group grants=%d",
			open, recent, overdue, inProgress, unitTasks, cancelled, reopened, groups, groupGrants)
	}
}

// freshDatabase creates an empty database next to the test database (the test
// role needs CREATEDB, as the disposable test servers have) and drops it after
// the test; it returns its DSN.
func freshDatabase(t *testing.T, adminDSN string) string {
	t.Helper()
	name := "goeland_demo_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	admin, err := pgx.Connect(t.Context(), adminDSN)
	if err != nil {
		t.Fatalf("connect to the test database: %v", err)
	}
	if _, err := admin.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		_ = admin.Close(context.Background())
		t.Fatalf("create a fresh database (the test role needs CREATEDB): %v", err)
	}
	t.Cleanup(func() {
		ctx := context.WithoutCancel(t.Context())
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop %s: %v", name, err)
		}
		_ = admin.Close(ctx)
	})
	u, err := url.Parse(adminDSN)
	if err != nil {
		t.Fatalf("parse the test DSN: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

// checkSubscriptionStory checks the subscribers of the story (GLD-111): Hugo
// follows the new building permits with a weekly digest, Emma the Chalet des
// Pins (§4.8); then delivers the outbox to the notifications, as the demo
// server does once started: the generated history, dated in the past, is told
// to no subscriber.
func checkSubscriptionStory(t *testing.T, dsn string) {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	rows, err := pool.Query(t.Context(), `
		SELECT u.display_name || ' ' || coalesce(s.business_ref_namespace || ' ' || split_part(s.business_ref, '-', 2), ct.code) || ' ' || array_to_string(ns.events, ',')
		       || ' ' || coalesce(d.period_hours::text, '-')
		FROM notification_subscription ns
		JOIN app_user u ON u.user_id = ns.user_id
		LEFT JOIN subject_ref s ON s.id = ns.case_id
		LEFT JOIN case_type ct ON ct.id = ns.case_type_id
		LEFT JOIN notification_digest d ON d.recipient_id = ns.user_id
		ORDER BY 1`)
	if err != nil {
		t.Fatalf("read the subscriptions: %v", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	want := []string{
		"Emma Jaquet OPC 000087 ENTRY_ADDED,ENTRY_VALIDATED,DOCUMENT_ADDED,CASE_STATUS -",
		"Hugo Delessert OPC_DEMANDE_PC CASE_OPENED 168",
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("subscriptions: %v (%v), want %v", got, err, want)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	consumer, err := notification.NewConsumer(pool, notification.ConsumerConfig{}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := outbox.NewWorker(pool, outbox.Config{}, quiet, consumer)
	if err != nil {
		t.Fatal(err)
	}
	worker.Drain(t.Context())
	var old int
	err = pool.QueryRow(t.Context(), `
		SELECT count(*) FROM notification n JOIN audit_event a ON a.id = n.audit_event_id
		WHERE n.category = $1 AND a.occurred_at < now() - interval '1 hour'`, string(notification.CategorySubscription)).Scan(&old)
	if err != nil || old != 0 {
		t.Errorf("the generated history notified %d subscriptions (%v)", old, err)
	}
}

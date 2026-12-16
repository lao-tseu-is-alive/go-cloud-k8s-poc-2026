package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/demodata"
)

func TestMCPCompactKeepsWhatAnAgentNeeds(t *testing.T) {
	api := &mcpAPI{publicURL: "https://demo.example.org"}
	answer := map[string]any{
		"case": map[string]any{
			"subjectRef":     map[string]any{"id": "c1", "kind": "SUBJECT_KIND_CASE", "displayLabel": "Permis", "createdAt": "2026-01-01T00:00:00Z"},
			"caseType":       map[string]any{"id": "t1", "code": "OPC_DEMANDE_PC", "label": "Permis de construire", "isActive": true},
			"recordMetadata": map[string]any{"version": 1},
			"description":    "",
			"outgoing":       false,
			"count":          float64(0),
		},
		"groups": []any{map[string]any{"relationshipType": map[string]any{"code": "CASE_HAS_ACTOR_REQUESTER", "label": "Affaire a demandeur", "roleLabel": "Requérant"}}},
	}
	got, err := json.Marshal(api.compact(answer))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"case":{"caseType":"Permis de construire [OPC_DEMANDE_PC]","count":0,"outgoing":false,` +
		`"subjectRef":{"displayLabel":"Permis","id":"c1","kind":"SUBJECT_KIND_CASE","url":"https://demo.example.org/cases/c1"}},` +
		`"groups":[{"relationshipType":"Requérant [CASE_HAS_ACTOR_REQUESTER]"}]}`
	if string(got) != want {
		t.Fatalf("compact:\n got %s\nwant %s", got, want)
	}
	stable := api.subjectURL(map[string]any{"id": "c2", "kind": "SUBJECT_KIND_CASE", "businessRef": "2026-000087", "businessRefNamespace": "OPC"})
	if stable != "https://demo.example.org/cases/ref/OPC/2026-000087" {
		t.Errorf("a case with a reference links by reference, got %s", stable)
	}
	for in, out := range map[string]string{"open": "CASE_STATUS_OPEN", " CASE_STATUS_CLOSED ": "CASE_STATUS_CLOSED", "": ""} {
		if v := enumValue("CASE_STATUS_", in); v != out {
			t.Errorf("enumValue(%q) = %q, want %q", in, v, out)
		}
	}
}

// checkMCP drives the MCP endpoint of the generated demo with the SDK's client
// (GLD-097): Bruno's tools read only what Bruno may read, a draft written
// through the agent carries the agent mark in the entry and the audit, the
// agent cannot rewrite a person's draft, and an unknown user has no endpoint.
func checkMCP(t *testing.T, srv *httptest.Server, ownerDSN string) {
	t.Helper()
	ctx := t.Context()
	session := connectMCP(t, srv.URL+"/mcp/bruno")
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 17 {
		t.Fatalf("list tools: %v (%d tools)", err, len(tools.Tools))
	}
	if me := callMCP(t, session, "whoami", nil, false); !strings.Contains(me, `"demoUser":"bruno"`) {
		t.Errorf("whoami: %s", me)
	}
	var tasks struct {
		Tasks []struct {
			CaseID string `json:"caseId"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(callMCP(t, session, "my_tasks", nil, false)), &tasks); err != nil || len(tasks.Tasks) == 0 {
		t.Fatalf("Bruno's tasks: %v", err)
	}
	caseID := tasks.Tasks[0].CaseID
	if got := callMCP(t, session, "get_case", map[string]any{"id": caseID}, false); !strings.Contains(got, `"timeline"`) || !strings.Contains(got, "/cases/ref/") {
		t.Errorf("get_case: %.300s", got)
	}
	checkMCPDrafts(t, session, srv, ownerDSN, caseID)
	checkMCPProposals(t, session, srv, ownerDSN, caseID)

	resp, err := http.Post(srv.URL+"/mcp/nobody", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("an unknown demo user: HTTP %d, want 400", resp.StatusCode)
	}
}

// checkMCPDrafts writes and rewrites a draft through the agent, checks its
// marks in the database, and checks that a person's draft stays the person's.
func checkMCPDrafts(t *testing.T, session *mcp.ClientSession, srv *httptest.Server, ownerDSN, caseID string) {
	t.Helper()
	var draft struct {
		Draft struct {
			ID string `json:"id"`
		} `json:"draft"`
	}
	content := map[string]any{"caseId": caseID, "entryType": "comment", "body": "Synthèse rédigée par l'assistant."}
	if err := json.Unmarshal([]byte(callMCP(t, session, "draft_timeline_entry", content, false)), &draft); err != nil || draft.Draft.ID == "" {
		t.Fatalf("draft_timeline_entry: %v", err)
	}
	callMCP(t, session, "update_draft_timeline_entry", map[string]any{"entryId": draft.Draft.ID, "entryType": "COMMENT", "body": "Texte revu."}, false)

	pool, err := pgxpool.New(t.Context(), ownerDSN)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	var origin, via string
	var audited, visibility int
	err = pool.QueryRow(t.Context(), `
		SELECT e.metadata->>'origin', e.metadata->>'via', e.visibility,
		       (SELECT count(*) FROM audit_event a WHERE a.metadata->>'timeline_entry_id' = e.id::text AND a.metadata->>'via' = 'MCP')
		  FROM case_timeline_entry e WHERE e.id = $1`, draft.Draft.ID).Scan(&origin, &via, &visibility, &audited)
	if err != nil || origin != "AGENT" || via != "MCP" || audited != 2 || visibility != 2 {
		t.Errorf("agent marks: origin=%q via=%q visibility=%d audit events via MCP=%d (want AGENT, MCP, 2 INTERNAL, 2): %v", origin, via, visibility, audited, err)
	}

	e := &e2e{t: t}
	person := e.call(srv, demodata.PublicToken("bruno"), "POST", "/api/cases/"+caseID+"/timeline",
		map[string]any{"entryType": "TIMELINE_ENTRY_TYPE_COMMENT", "body": "Brouillon d'une personne", "title": "via MCP"})
	if person.status != http.StatusOK || str(person.body, "entry", "metadata", "origin") != "" {
		t.Fatalf("a person's draft through REST carries no agent mark: HTTP %d %v", person.status, person.body)
	}
	refused := callMCP(t, session, "update_draft_timeline_entry", map[string]any{"entryId": str(person.body, "entry", "id"), "entryType": "COMMENT", "body": "x"}, true)
	if !strings.Contains(refused, "only the drafts it wrote") {
		t.Errorf("the agent rewrote a person's draft: %s", refused)
	}
}

// checkMCPProposals proposes two tasks through the agent (GLD-030, v2 §50
// steps 26-27): nothing exists until a person decides, an administrator
// accepts one after editing its title, Bruno rejects the other with a reason,
// and the proposal keeps the agent's channel and client.
func checkMCPProposals(t *testing.T, session *mcp.ClientSession, srv *httptest.Server, ownerDSN, caseID string) {
	t.Helper()
	var catalogue struct {
		TaskTypes []string         `json:"taskTypes"` // "Label [CODE]"
		LinkTypes []map[string]any `json:"linkTypes"`
	}
	if err := json.Unmarshal([]byte(callMCP(t, session, "proposal_catalogue", nil, false)), &catalogue); err != nil || len(catalogue.TaskTypes) == 0 || len(catalogue.LinkTypes) == 0 {
		t.Fatalf("proposal_catalogue: %v %+v", err, catalogue)
	}
	_, taskType, _ := strings.Cut(strings.TrimSuffix(catalogue.TaskTypes[0], "]"), "[")
	ids := make([]string, 2)
	for i := range ids {
		var answer struct {
			Proposal struct {
				ID string `json:"id"`
			} `json:"proposal"`
		}
		task := map[string]any{"caseId": caseID, "taskTypeCode": taskType, "title": "Relancer le requérant",
			"dueAt": "2026-12-24", "rationale": "Les pièces demandées manquent toujours.", "model": "test-model"}
		if err := json.Unmarshal([]byte(callMCP(t, session, "propose_task", task, false)), &answer); err != nil || answer.Proposal.ID == "" {
			t.Fatalf("propose_task: %v", err)
		}
		ids[i] = answer.Proposal.ID
	}
	if got := callMCP(t, session, "get_case", map[string]any{"id": caseID}, false); !strings.Contains(got, ids[0]) {
		t.Errorf("get_case does not show the pending proposal: %.300s", got)
	}
	callMCP(t, session, "propose_circulation_answer", map[string]any{"recipientId": caseID, "response": "FAVORABLE", "rationale": "x"}, true)

	e := &e2e{t: t}
	applied := map[string]any{"task": map[string]any{"taskTypeCode": taskType, "title": "Relancer le requérant par courrier"}}
	accepted := e.call(srv, demodata.PublicToken("alice"), "POST", "/api/proposals/"+ids[0]+"/accept", map[string]any{"applied": applied})
	if accepted.status != http.StatusOK || str(accepted.body, "proposal", "status") != "PROPOSAL_STATUS_ACCEPTED" || str(accepted.body, "proposal", "resultId") == "" {
		t.Fatalf("accept the proposed task: HTTP %d %v", accepted.status, accepted.body)
	}
	rejected := e.call(srv, demodata.PublicToken("bruno"), "POST", "/api/proposals/"+ids[1]+"/reject", map[string]any{"reason": "Déjà fait par téléphone."})
	if rejected.status != http.StatusOK || str(rejected.body, "proposal", "status") != "PROPOSAL_STATUS_REJECTED" {
		t.Fatalf("reject the proposed task: HTTP %d %v", rejected.status, rejected.body)
	}

	pool, err := pgxpool.New(t.Context(), ownerDSN)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	var channel, client, model, title, origin string
	err = pool.QueryRow(t.Context(), `
		SELECT a.channel, coalesce(a.client_name, ''), coalesce(a.declared_model, ''), t.title, t.origin::text
		  FROM ai_action a JOIN case_task t ON t.id = a.result_id WHERE a.id = $1`, ids[0]).Scan(&channel, &client, &model, &title, &origin)
	if err != nil || channel != "MCP" || client == "" || model != "test-model" || title != "Relancer le requérant par courrier" || origin != "4" {
		t.Errorf("accepted proposal: channel=%q client=%q model=%q task title=%q origin=%s: %v", channel, client, model, title, origin, err)
	}
}

// connectMCP opens a client session on an MCP endpoint.
func connectMCP(t *testing.T, endpoint string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "goeland-test", Version: "0"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: endpoint, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatalf("connect to %s: %v", endpoint, err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// callMCP calls a tool and returns its text, failing unless its error state
// is wantError.
func callMCP(t *testing.T, session *mcp.ClientSession, name string, args map[string]any, wantError bool) string {
	t.Helper()
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	text := ""
	if len(res.Content) > 0 {
		if c, ok := res.Content[0].(*mcp.TextContent); ok {
			text = c.Text
		}
	}
	if res.IsError != wantError {
		t.Fatalf("%s: error=%v, want %v: %.300s", name, res.IsError, wantError, text)
	}
	return text
}

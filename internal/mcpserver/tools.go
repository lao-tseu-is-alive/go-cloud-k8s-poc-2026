package mcpserver

// The tools of the MCP endpoint (GLD-097): task-oriented tools over the REST
// API, not one per RPC. Reads are marked read-only; the writes change nothing
// by themselves: draft timeline entries a person validates, and proposals
// (GLD-030: a task, a link, a circulation answer) a person accepts or rejects
// in the application.

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/demodata"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/agentctx"
)

// Page sizes of the list tools.
const (
	mcpDefaultPageSize = 20
	mcpMaxPageSize     = 50
	// mcpTimelinePageSize is the number of timeline entries get_case returns.
	mcpTimelinePageSize = 30
)

// mcpToolResult is what every tool returns: the compacted answer.
type mcpToolResult = map[string]any

// pageInput is the paging of a list tool.
type pageInput struct {
	// PageSize is the number of results wanted.
	PageSize int `json:"pageSize,omitempty" jsonschema:"number of results, 1 to 50 (default 20)"`
	// PageToken continues a previous answer.
	PageToken string `json:"pageToken,omitempty" jsonschema:"nextPageToken of the previous answer, to read the next page"`
}

// query returns the paging as API query parameters.
func (p pageInput) query() url.Values {
	size := p.PageSize
	if size <= 0 {
		size = mcpDefaultPageSize
	}
	q := url.Values{"pageSize": {strconv.Itoa(min(size, mcpMaxPageSize))}}
	if p.PageToken != "" {
		q.Set("pageToken", p.PageToken)
	}
	return q
}

// idInput names one record.
type idInput struct {
	// ID is the record's id.
	ID string `json:"id" jsonschema:"the record's id (a UUID, as given by search or another answer)"`
}

// searchInput is the input of search.
type searchInput struct {
	// Query holds the words to find.
	Query string `json:"query" jsonschema:"words to find in labels and business references (start of words, accents ignored)"`
	// Kinds restricts the search to some kinds.
	Kinds []string `json:"kinds,omitempty" jsonschema:"restrict to these kinds: CASE, DOCUMENT, ACTOR, THING, ORG_UNIT, GROUP, USER"`
	// Limit is the number of results per kind.
	Limit int `json:"limit,omitempty" jsonschema:"results per kind, 1 to 20 (default 5)"`
}

// searchCasesInput is the input of search_cases.
type searchCasesInput struct {
	// Query holds the words to find.
	Query string `json:"query,omitempty" jsonschema:"words to find in the title, description or business reference"`
	// CaseTypeCode keeps one case type.
	CaseTypeCode string `json:"caseTypeCode,omitempty" jsonschema:"case type code, the [CODE] of a case type"`
	// Status keeps one case status.
	Status string `json:"status,omitempty" jsonschema:"OPEN, IN_PROGRESS, SUSPENDED or CLOSED"`
	// MyActivity keeps the cases of the user's activity.
	MyActivity bool `json:"myActivity,omitempty" jsonschema:"only the cases the user changed or consulted, most recent first"`
	pageInput
}

// relatedInput is the input of list_related.
type relatedInput struct {
	// SubjectID is the record whose relationships are listed.
	SubjectID string `json:"subjectId" jsonschema:"the record whose relationships to list"`
	// RelationshipTypeCode names the role group.
	RelationshipTypeCode string `json:"relationshipTypeCode" jsonschema:"the [CODE] of a role group of the record (from its roles)"`
	// Outgoing is the group's direction.
	Outgoing bool `json:"outgoing" jsonschema:"the group's direction, as given with it (outgoing)"`
	pageInput
}

// myTasksInput is the input of my_tasks.
type myTasksInput struct {
	// IncludeUnits adds the tasks of the user's units.
	IncludeUnits bool `json:"includeUnits,omitempty" jsonschema:"also the tasks assigned to the user's units"`
	pageInput
}

// historyInput is the input of get_history.
type historyInput struct {
	// SubjectID is the record whose audit trail is read.
	SubjectID string `json:"subjectId" jsonschema:"the record whose audit trail to read"`
	pageInput
}

// draftContent is the content of a draft timeline entry.
type draftContent struct {
	// EntryType is the nature of the entry.
	EntryType string `json:"entryType" jsonschema:"COMMENT, OPINION, DECISION, REQUEST, RESPONSE or VALIDATION"`
	// Title is an optional headline.
	Title string `json:"title,omitempty" jsonschema:"optional headline, at most 500 characters"`
	// Body is the text of the entry.
	Body string `json:"body" jsonschema:"the text of the entry"`
	// Visibility is the audience of the entry.
	Visibility string `json:"visibility,omitempty" jsonschema:"INTERNAL (default: the administration only), CASE_PARTICIPANTS (everyone taking part, outside parties included) or RESTRICTED; widen it only when the user asks"`
}

// request returns the content as the API's request fields.
func (d draftContent) request() map[string]any {
	body := map[string]any{
		"entryType": enumValue("TIMELINE_ENTRY_TYPE_", d.EntryType),
		"title":     d.Title,
		"body":      d.Body,
	}
	if d.Visibility != "" {
		body["visibility"] = enumValue("TIMELINE_VISIBILITY_", d.Visibility)
	}
	return body
}

// draftInput is the input of draft_timeline_entry.
type draftInput struct {
	// CaseID is the case receiving the entry.
	CaseID string `json:"caseId" jsonschema:"the open case receiving the entry"`
	draftContent
}

// updateDraftInput is the input of update_draft_timeline_entry.
type updateDraftInput struct {
	// EntryID is the draft to rewrite.
	EntryID string `json:"entryId" jsonschema:"a draft written through this assistant"`
	// Reason says why it changes.
	Reason string `json:"reason,omitempty" jsonschema:"why it changes"`
	draftContent
}

// proposalInput is what every proposal carries besides its payload.
type proposalInput struct {
	// Rationale explains the proposal to the person deciding.
	Rationale string `json:"rationale" jsonschema:"why you propose it, in the user's language, for the person who decides (facts and sources from the case)"`
	// Model is the model the agent says it is.
	Model string `json:"model,omitempty" jsonschema:"the model you are, as you know it (recorded as declared, not verified)"`
}

// proposeTaskInput is the input of propose_task.
type proposeTaskInput struct {
	// CaseID is the case receiving the task.
	CaseID string `json:"caseId" jsonschema:"the open case"`
	// TaskTypeCode is the task type.
	TaskTypeCode string `json:"taskTypeCode" jsonschema:"the [CODE] of a task type (proposal_catalogue)"`
	// Title is the task title.
	Title string `json:"title" jsonschema:"what to do, at most 500 characters"`
	// Description details the work.
	Description string `json:"description,omitempty" jsonschema:"details, at most 4000 characters"`
	// DueAt is the deadline.
	DueAt string `json:"dueAt,omitempty" jsonschema:"deadline, a date (YYYY-MM-DD, 17:00 that day) or an RFC 3339 time"`
	// AssigneeUserID assigns a user.
	AssigneeUserID string `json:"assigneeUserId,omitempty" jsonschema:"the id of an internal user to assign, or nothing"`
	// AssigneeOrgUnitID assigns a unit.
	AssigneeOrgUnitID string `json:"assigneeOrgUnitId,omitempty" jsonschema:"the id of an org unit to assign instead of a user"`
	proposalInput
}

// proposeLinkInput is the input of propose_link.
type proposeLinkInput struct {
	// CaseID is one end of the link.
	CaseID string `json:"caseId" jsonschema:"the open case"`
	// RelationshipTypeCode is the link type.
	RelationshipTypeCode string `json:"relationshipTypeCode" jsonschema:"the [CODE] of a link type between a case and that record (proposal_catalogue)"`
	// OtherSubjectID is the other end.
	OtherSubjectID string `json:"otherSubjectId" jsonschema:"the id of the document, actor or thing to link"`
	// CaseIsTarget reverses the link.
	CaseIsTarget bool `json:"caseIsTarget,omitempty" jsonschema:"true when the link type goes from that record to the case (its sourceKind is not CASE)"`
	proposalInput
}

// proposeAnswerInput is the input of propose_circulation_answer.
type proposeAnswerInput struct {
	// RecipientID is the circulation step.
	RecipientID string `json:"recipientId" jsonschema:"the id of a circulation recipient addressed to the user (get_case, circulations)"`
	// Response is the answer.
	Response string `json:"response" jsonschema:"FAVORABLE, UNFAVORABLE, COMMENT, NOT_CONCERNED or NEED_MORE_INFO"`
	// Text details the answer.
	Text string `json:"text,omitempty" jsonschema:"the answer's text, required for COMMENT and NEED_MORE_INFO"`
	proposalInput
}

// readOnly and draftWriting are the annotations of the two kinds of tool.
var (
	readOnly     = &mcp.ToolAnnotations{ReadOnlyHint: true}
	draftWriting = &mcp.ToolAnnotations{DestructiveHint: new(false)}
)

// addMCPTools registers the tools of one demo user.
func addMCPTools(server *mcp.Server, api *mcpAPI, userKey string, demo *demodata.Dataset) {
	addTool(server, "whoami", "The demo user you act as: identity, scopes, today's date and the demo dataset.", readOnly,
		func(ctx context.Context, _ struct{}) (mcpToolResult, error) { return whoami(ctx, api, userKey, demo) })
	addTool(server, "search", "Search every kind of record by words (cases, documents, actors, things, units, groups, users).", readOnly,
		func(ctx context.Context, in searchInput) (mcpToolResult, error) { return search(ctx, api, in) })
	addTool(server, "search_cases", "List cases (affaires) with filters: words, type, status, the user's own activity.", readOnly,
		func(ctx context.Context, in searchCasesInput) (mcpToolResult, error) {
			return searchCases(ctx, api, in)
		})
	addTool(server, "get_case", "One case in full: its data, roles (parties, documents, things) with counts, timeline, tasks, circulations and proposals.", readOnly,
		func(ctx context.Context, in idInput) (mcpToolResult, error) { return getCase(ctx, api, in.ID) })
	for _, kind := range []struct{ name, path, what string }{
		{"get_actor", "/api/actors/", "an actor (a person or an organization outside the administration)"},
		{"get_thing", "/api/things/", "a thing (parcel, building, street, tree...)"},
		{"get_document", "/api/documents/", "a document (metadata and versions, not the file)"},
	} {
		addTool(server, kind.name, "One record: "+kind.what+", with its roles grouped and counted.", readOnly,
			func(ctx context.Context, in idInput) (mcpToolResult, error) {
				return getRecord(ctx, api, kind.path, in.ID)
			})
	}
	addTool(server, "list_related", "The records of one role group of a record (e.g. the requesters of a case), with details.", readOnly,
		func(ctx context.Context, in relatedInput) (mcpToolResult, error) { return listRelated(ctx, api, in) })
	addTool(server, "my_tasks", "The open tasks assigned to the user (optionally to the user's units).", readOnly,
		func(ctx context.Context, in myTasksInput) (mcpToolResult, error) { return myTasks(ctx, api, in) })
	addTool(server, "my_dashboard", "The cases and documents the user changed or consulted lately, most recent first.", readOnly,
		func(ctx context.Context, in pageInput) (mcpToolResult, error) { return myDashboard(ctx, api, in) })
	addTool(server, "get_history", "The audit trail of a record: who changed what, when and why.", readOnly,
		func(ctx context.Context, in historyInput) (mcpToolResult, error) { return getHistory(ctx, api, in) })
	addTool(server, "draft_timeline_entry", "Write a DRAFT entry in a case timeline (suivi). A person validates or withdraws it in the application; it is marked as written by the assistant.", draftWriting,
		func(ctx context.Context, in draftInput) (mcpToolResult, error) { return draftEntry(ctx, api, in) })
	addTool(server, "update_draft_timeline_entry", "Rewrite a draft entry this assistant wrote (never a person's draft); give the whole new content.", draftWriting,
		func(ctx context.Context, in updateDraftInput) (mcpToolResult, error) {
			return updateDraft(ctx, api, in)
		})
	addProposalTools(server, api)
}

// addProposalTools registers the proposal tools (GLD-030): nothing changes
// until a person accepts the proposal in the application.
func addProposalTools(server *mcp.Server, api *mcpAPI) {
	addTool(server, "proposal_catalogue", "The task types and the link types between a case and another record, to propose a task or a link.", readOnly,
		func(ctx context.Context, _ struct{}) (mcpToolResult, error) { return proposalCatalogue(ctx, api) })
	addTool(server, "propose_task", "PROPOSE a task on a case. Nothing is created: a person accepts (possibly edited) or rejects it in the application.", draftWriting,
		func(ctx context.Context, in proposeTaskInput) (mcpToolResult, error) {
			return proposeTask(ctx, api, in)
		})
	addTool(server, "propose_link", "PROPOSE to link a document, actor or thing to a case with a role. Nothing is linked until a person accepts it.", draftWriting,
		func(ctx context.Context, in proposeLinkInput) (mcpToolResult, error) {
			return proposeLink(ctx, api, in)
		})
	addTool(server, "propose_circulation_answer", "PROPOSE the answer of a circulation step addressed to the user. Nothing is sent until the user accepts it.", draftWriting,
		func(ctx context.Context, in proposeAnswerInput) (mcpToolResult, error) {
			return proposeAnswer(ctx, api, in)
		})
}

// addTool registers a tool whose handler takes the typed input and returns
// the answer; an error becomes a tool error the agent reads.
func addTool[In any](server *mcp.Server, name, description string, annotations *mcp.ToolAnnotations, run func(context.Context, In) (mcpToolResult, error)) {
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description, Annotations: annotations},
		func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
			name, version := mcpClient(req)
			out, err := run(agentctx.WithClient(agentctx.WithOrigin(ctx, agentctx.ChannelMCP), name, version), in)
			if err != nil {
				return nil, nil, err
			}
			return nil, out, nil
		})
}

// mcpClient is the client the agent connected with, as it announced itself:
// its initialize parameters when the session kept them, otherwise its
// User-Agent (a stateless session has no initialize state).
func mcpClient(req *mcp.CallToolRequest) (name, version string) {
	if req == nil {
		return "", ""
	}
	if req.Session != nil {
		if params := req.Session.InitializeParams(); params != nil && params.ClientInfo != nil {
			return params.ClientInfo.Name, params.ClientInfo.Version
		}
	}
	if req.Extra != nil && req.Extra.Header != nil {
		name, version, _ = strings.Cut(req.Extra.Header.Get("User-Agent"), "/")
		version, _, _ = strings.Cut(version, " ")
	}
	return name, version
}

// whoami reads the caller and adds the demo context.
func whoami(ctx context.Context, api *mcpAPI, userKey string, demo *demodata.Dataset) (mcpToolResult, error) {
	me, err := api.get(ctx, "/api/me", nil)
	if err != nil {
		return nil, err
	}
	out := mcpToolResult{"demoUser": userKey, "me": api.compact(me), "today": time.Now().Format(time.DateOnly)}
	if demo != nil {
		out["demo"] = map[string]any{"profile": demo.Profile, "language": demo.Language, "persistence": demoPersistence(demo)}
	}
	return out, nil
}

// search runs the global search.
func search(ctx context.Context, api *mcpAPI, in searchInput) (mcpToolResult, error) {
	q := url.Values{"query": {in.Query}}
	for _, kind := range in.Kinds {
		q.Add("kinds", enumValue("SUBJECT_KIND_", kind))
	}
	if in.Limit > 0 {
		q.Set("limitPerKind", strconv.Itoa(min(in.Limit, 20)))
	}
	return api.compactGet(ctx, "/api/subjects:search", q)
}

// searchCases lists cases.
func searchCases(ctx context.Context, api *mcpAPI, in searchCasesInput) (mcpToolResult, error) {
	q := in.query()
	setIf(q, "query", in.Query)
	setIf(q, "caseTypeCode", in.CaseTypeCode)
	setIf(q, "status", enumValue("CASE_STATUS_", in.Status))
	if in.MyActivity {
		q.Set("myActivity", "true")
	}
	return api.compactGet(ctx, "/api/cases/search", q)
}

// getCase gathers a case, its role groups, timeline, tasks, circulations and
// proposals.
func getCase(ctx context.Context, api *mcpAPI, id string) (mcpToolResult, error) {
	id = url.PathEscape(id)
	timeline := url.Values{"pageSize": {strconv.Itoa(mcpTimelinePageSize)}}
	parts := []struct {
		key, path, field string
		query            url.Values
	}{
		{"case", "/api/cases/" + id, "case", nil},
		{"roles", "/api/subjects/" + id + "/relationship-summary", "groups", nil},
		{"timeline", "/api/cases/" + id + "/timeline", "entries", timeline},
		{"tasks", "/api/cases/" + id + "/tasks", "tasks", nil},
		{"circulations", "/api/cases/" + id + "/circulations", "circulations", nil},
		{"proposals", "/api/cases/" + id + "/proposals", "proposals", nil},
	}
	out := mcpToolResult{}
	for _, part := range parts {
		answer, err := api.get(ctx, part.path, part.query)
		if err != nil {
			return nil, err
		}
		out[part.key] = api.compact(answer[part.field])
	}
	return out, nil
}

// getRecord reads an actor, a thing or a document and its role groups.
func getRecord(ctx context.Context, api *mcpAPI, path, id string) (mcpToolResult, error) {
	id = url.PathEscape(id)
	record, err := api.get(ctx, path+id, nil)
	if err != nil {
		return nil, err
	}
	roles, err := api.get(ctx, "/api/subjects/"+id+"/relationship-summary", nil)
	if err != nil {
		return nil, err
	}
	return mcpToolResult{"record": api.compact(record), "roles": api.compact(roles["groups"])}, nil
}

// listRelated lists one role group of a record.
func listRelated(ctx context.Context, api *mcpAPI, in relatedInput) (mcpToolResult, error) {
	q := in.query()
	q.Set("relationshipTypeCode", in.RelationshipTypeCode)
	q.Set("outgoing", strconv.FormatBool(in.Outgoing))
	q.Set("includeDetails", "true")
	return api.compactGet(ctx, "/api/subjects/"+url.PathEscape(in.SubjectID)+"/relationships", q)
}

// myTasks lists the caller's open tasks.
func myTasks(ctx context.Context, api *mcpAPI, in myTasksInput) (mcpToolResult, error) {
	q := in.query()
	q.Add("statuses", "TASK_STATUS_OPEN")
	q.Add("statuses", "TASK_STATUS_IN_PROGRESS")
	if in.IncludeUnits {
		q.Set("includeUnits", "true")
	}
	return api.compactGet(ctx, "/api/tasks/mine", q)
}

// myDashboard lists the cases and documents of the caller's recent activity.
func myDashboard(ctx context.Context, api *mcpAPI, in pageInput) (mcpToolResult, error) {
	out := mcpToolResult{}
	for key, path := range map[string]string{"cases": "/api/cases/search", "documents": "/api/documents/search"} {
		q := in.query()
		q.Set("myActivity", "true")
		answer, err := api.get(ctx, path, q)
		if err != nil {
			return nil, err
		}
		out[key] = api.compact(answer)
	}
	return out, nil
}

// getHistory reads the audit trail of a record.
func getHistory(ctx context.Context, api *mcpAPI, in historyInput) (mcpToolResult, error) {
	return api.compactGet(ctx, "/api/subjects/"+url.PathEscape(in.SubjectID)+"/audit", in.query())
}

// draftEntry writes a draft timeline entry.
func draftEntry(ctx context.Context, api *mcpAPI, in draftInput) (mcpToolResult, error) {
	answer, err := api.call(ctx, http.MethodPost, "/api/cases/"+url.PathEscape(in.CaseID)+"/timeline", nil, in.request())
	if err != nil {
		return nil, err
	}
	return mcpToolResult{"draft": api.compact(answer["entry"]), "next": "a person validates or withdraws this draft in the case's timeline"}, nil
}

// updateDraft rewrites a draft the agent wrote.
func updateDraft(ctx context.Context, api *mcpAPI, in updateDraftInput) (mcpToolResult, error) {
	body := in.request()
	setBodyIf(body, "reason", in.Reason)
	answer, err := api.call(ctx, http.MethodPatch, "/api/timeline-entries/"+url.PathEscape(in.EntryID), nil, body)
	if err != nil {
		return nil, err
	}
	return mcpToolResult{"draft": api.compact(answer["entry"])}, nil
}

// proposalCatalogue lists the active task types and the link types with a case at one end.
func proposalCatalogue(ctx context.Context, api *mcpAPI) (mcpToolResult, error) {
	tasks, err := api.get(ctx, "/api/task-types", url.Values{"onlyActive": {"true"}})
	if err != nil {
		return nil, err
	}
	out := mcpToolResult{"taskTypes": api.compact(tasks["taskTypes"])}
	links, seen := make([]any, 0), map[any]bool{}
	for _, side := range []string{"sourceKind", "targetKind"} {
		answer, err := api.get(ctx, "/api/relationship-types", url.Values{"onlyActive": {"true"}, side: {"SUBJECT_KIND_CASE"}})
		if err != nil {
			return nil, err
		}
		types, _ := answer["relationshipTypes"].([]any)
		for _, rt := range types {
			summary := linkTypeSummary(rt)
			if !seen[summary["code"]] {
				seen[summary["code"]] = true
				links = append(links, summary)
			}
		}
	}
	out["linkTypes"] = links
	return out, nil
}

// linkTypeSummary keeps what an agent needs of a relationship type.
func linkTypeSummary(rt any) map[string]any {
	m, _ := rt.(map[string]any)
	out := map[string]any{}
	for _, key := range []string{"code", "label", "roleLabel", "sourceKind", "targetKind"} {
		if v, ok := m[key]; ok && v != "" {
			out[key] = v
		}
	}
	return out
}

// proposeTask proposes a task.
func proposeTask(ctx context.Context, api *mcpAPI, in proposeTaskInput) (mcpToolResult, error) {
	t := map[string]any{"taskTypeCode": in.TaskTypeCode, "title": in.Title}
	setBodyIf(t, "description", in.Description)
	setBodyIf(t, "assigneeUserId", in.AssigneeUserID)
	setBodyIf(t, "assigneeOrgUnitId", in.AssigneeOrgUnitID)
	if in.DueAt != "" {
		due, err := deadline(in.DueAt)
		if err != nil {
			return nil, err
		}
		t["dueAt"] = due
	}
	return api.propose(ctx, "/api/cases/"+url.PathEscape(in.CaseID)+"/proposals/task", map[string]any{"task": t}, in.proposalInput)
}

// proposeLink proposes a link between a case and another record.
func proposeLink(ctx context.Context, api *mcpAPI, in proposeLinkInput) (mcpToolResult, error) {
	source, target := in.CaseID, in.OtherSubjectID
	if in.CaseIsTarget {
		source, target = target, source
	}
	link := map[string]any{"relationshipTypeCode": in.RelationshipTypeCode, "sourceSubjectId": source, "targetSubjectId": target}
	return api.propose(ctx, "/api/cases/"+url.PathEscape(in.CaseID)+"/proposals/relationship", map[string]any{"relationship": link}, in.proposalInput)
}

// proposeAnswer proposes the answer of a circulation step.
func proposeAnswer(ctx context.Context, api *mcpAPI, in proposeAnswerInput) (mcpToolResult, error) {
	body := map[string]any{"response": enumValue("CIRCULATION_RESPONSE_", in.Response)}
	setBodyIf(body, "text", in.Text)
	return api.propose(ctx, "/api/circulation-recipients/"+url.PathEscape(in.RecipientID)+"/proposals", body, in.proposalInput)
}

// propose sends a proposal with its rationale and declared model.
func (a *mcpAPI) propose(ctx context.Context, path string, body map[string]any, in proposalInput) (mcpToolResult, error) {
	setBodyIf(body, "rationale", in.Rationale)
	setBodyIf(body, "declaredModel", in.Model)
	answer, err := a.call(ctx, http.MethodPost, path, nil, body)
	if err != nil {
		return nil, err
	}
	return mcpToolResult{"proposal": a.compact(answer["proposal"]), "next": "a person accepts or rejects this proposal in the application"}, nil
}

// deadline reads a date (17:00 that day in Switzerland) or an RFC 3339 time.
func deadline(value string) (string, error) {
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t.UTC().Format(time.RFC3339), nil
	}
	zurich, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		return "", fmt.Errorf("load the Swiss time zone: %w", err)
	}
	day, err := time.ParseInLocation(time.DateOnly, value, zurich)
	if err != nil {
		return "", fmt.Errorf("dueAt %q is neither a date (YYYY-MM-DD) nor an RFC 3339 time", value)
	}
	return day.Add(17 * time.Hour).UTC().Format(time.RFC3339), nil
}

// compactGet is get followed by compact.
func (a *mcpAPI) compactGet(ctx context.Context, path string, query url.Values) (mcpToolResult, error) {
	answer, err := a.get(ctx, path, query)
	if err != nil {
		return nil, err
	}
	return a.compactObject(answer), nil
}

// setIf sets a query parameter when value is not empty.
func setIf(q url.Values, key, value string) {
	if value != "" {
		q.Set(key, value)
	}
}

// setBodyIf sets a body field when value is not empty.
func setBodyIf(body map[string]any, key, value string) {
	if value != "" {
		body[key] = value
	}
}

package main

// The tools of the MCP endpoint (GLD-097): about ten task-oriented tools over
// the REST API, not one per RPC. Reads are marked read-only; the only writes
// are draft timeline entries, which change nothing until a person validates
// them in the application.

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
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

// readOnly and draftWriting are the annotations of the two kinds of tool.
var (
	readOnly     = &mcp.ToolAnnotations{ReadOnlyHint: true}
	draftWriting = &mcp.ToolAnnotations{DestructiveHint: new(false)}
)

// addMCPTools registers the tools of one demo user.
func addMCPTools(server *mcp.Server, api *mcpAPI, userKey string, demo *demoDataset) {
	addTool(server, "whoami", "The demo user you act as: identity, scopes, today's date and the demo dataset.", readOnly,
		func(ctx context.Context, _ struct{}) (mcpToolResult, error) { return whoami(ctx, api, userKey, demo) })
	addTool(server, "search", "Search every kind of record by words (cases, documents, actors, things, units, groups, users).", readOnly,
		func(ctx context.Context, in searchInput) (mcpToolResult, error) { return search(ctx, api, in) })
	addTool(server, "search_cases", "List cases (affaires) with filters: words, type, status, the user's own activity.", readOnly,
		func(ctx context.Context, in searchCasesInput) (mcpToolResult, error) {
			return searchCases(ctx, api, in)
		})
	addTool(server, "get_case", "One case in full: its data, roles (parties, documents, things) with counts, timeline, tasks and circulations.", readOnly,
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
}

// addTool registers a tool whose handler takes the typed input and returns
// the answer; an error becomes a tool error the agent reads.
func addTool[In any](server *mcp.Server, name, description string, annotations *mcp.ToolAnnotations, run func(context.Context, In) (mcpToolResult, error)) {
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description, Annotations: annotations},
		func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
			out, err := run(ctx, in)
			if err != nil {
				return nil, nil, err
			}
			return nil, out, nil
		})
}

// whoami reads the caller and adds the demo context.
func whoami(ctx context.Context, api *mcpAPI, userKey string, demo *demoDataset) (mcpToolResult, error) {
	me, err := api.get(ctx, "/api/me", nil)
	if err != nil {
		return nil, err
	}
	out := mcpToolResult{"demoUser": userKey, "me": api.compact(me), "today": time.Now().Format(time.DateOnly)}
	if demo != nil {
		out["demo"] = map[string]any{"profile": demo.Profile, "language": demo.Language}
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

// getCase gathers a case, its role groups, timeline, tasks and circulations.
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

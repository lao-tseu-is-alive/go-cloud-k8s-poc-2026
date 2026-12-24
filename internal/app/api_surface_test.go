package app

import (
	"encoding/base64"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/ooxml/ooxmltest"
)

// TestAPISurface calls, over REST against the real handler, every RPC the §50
// scenario does not reach: reads, searches, updates, deletions, the reference
// catalogues and the not-found mapping of each adapter. It proves each REST
// binding exists and that the adapters parse requests and map domain errors
// (GLD-042). Same database requirement as TestScenarioV2.
func TestAPISurface(t *testing.T) {
	s := &surface{e2e: newE2E(t), token: strings.ReplaceAll(uuid.NewString(), "-", "")[:10]}
	s.catalogues()
	s.core()
	s.actors()
	s.cases()
	s.things()
	s.documents()
	s.orgUnits()
	s.tasksAndCirculations()
	s.access()
	s.retention()
	s.letters()
	s.portal()
	s.notifications()
}

// notifications covers the employee's notifications and preferences and the
// administrators' failed mails (GLD-102); what they hold is tested in
// internal/integration.
func (s *surface) notifications() {
	s.ok("GET", "/api/notifications?unreadOnly=true&pageSize=10", nil)
	s.ok("POST", "/api/notifications:read", map[string]any{"all": true})
	s.fails(codeInvalidArgument, "POST", "/api/notifications:read", map[string]any{"ids": []string{"not-a-uuid"}})
	prefs := list(s.ok("GET", "/api/notification-preferences", nil), "preferences")
	if len(prefs) != 4 {
		s.t.Fatalf("an employee has four categories: %v", prefs)
	}
	updated := list(s.ok("PATCH", "/api/notification-preferences", map[string]any{
		"preferences": []map[string]any{{"category": "NOTIFICATION_CATEGORY_TASK_UNIT", "email": false}},
	}), "preferences")
	if len(updated) != 4 {
		s.t.Fatalf("update preferences: %v", updated)
	}
	s.fails(codeInvalidArgument, "PATCH", "/api/notification-preferences", map[string]any{
		"preferences": []map[string]any{{"category": "NOTIFICATION_CATEGORY_SHARE", "email": false}},
	})
	s.ok("GET", "/api/notifications/failed", nil)
	s.expect(s.call(s.writer, writerToken, "GET", "/api/notifications/failed", nil), codePermissionDenied, "the failed mails are the administrators'")
	s.subscriptions()
}

// subscriptions covers one's subscriptions and digest (GLD-111); what they
// notify is tested in internal/integration.
func (s *surface) subscriptions() {
	sub := s.ok("PUT", "/api/notification-subscriptions", map[string]any{"caseId": s.caseID})
	if events := list(sub, "subscription", "events"); len(events) != 3 {
		s.t.Fatalf("a case subscription takes the default events: %v", sub)
	}
	s.ok("PUT", "/api/notification-subscriptions", map[string]any{"caseTypeCode": "GENERIC_REQUEST", "events": []string{"NOTIFICATION_SUBSCRIPTION_EVENT_CASE_OPENED", "NOTIFICATION_SUBSCRIPTION_EVENT_CASE_STATUS"}})
	s.fails(codeInvalidArgument, "PUT", "/api/notification-subscriptions", map[string]any{"caseId": s.caseID, "events": []string{"NOTIFICATION_SUBSCRIPTION_EVENT_CASE_OPENED"}})
	s.fails(codeInvalidArgument, "PUT", "/api/notification-subscriptions", map[string]any{"events": []string{"NOTIFICATION_SUBSCRIPTION_EVENT_TASK"}})
	s.fails(codeNotFound, "PUT", "/api/notification-subscriptions", map[string]any{"caseId": uuid.NewString()})
	s.fails(codeNotFound, "PUT", "/api/notification-subscriptions", map[string]any{"caseTypeCode": s.code("NO_TYPE")})
	mine := s.ok("GET", "/api/notification-subscriptions?caseId="+s.caseID, nil)
	if digest, _ := mine["digest"].(map[string]any); len(list(mine, "subscriptions")) != 1 || digest["periodHours"] == nil {
		s.t.Fatalf("the case's subscription and the digest: %v", mine)
	}
	digest := s.ok("PATCH", "/api/notification-digest", map[string]any{"digest": map[string]any{"periodHours": 48, "sendHour": 8}})
	if str(digest, "digest", "nextDigestAt") == "" {
		s.t.Fatalf("the digest tells when it is due: %v", digest)
	}
	s.fails(codeInvalidArgument, "PATCH", "/api/notification-digest", map[string]any{"digest": map[string]any{"periodHours": 0, "sendHour": 8}})
	id := str(sub, "subscription", "id")
	s.expect(s.call(s.writer, writerToken, "DELETE", "/api/notification-subscriptions/"+id, nil), codeNotFound, "another person's subscription")
	s.ok("DELETE", "/api/notification-subscriptions/"+id, nil)
	s.fails(codeNotFound, "DELETE", "/api/notification-subscriptions/"+id, nil)
}

// gRPC status codes asserted by the surface test.
const (
	codeNotFound      = 5
	codeAlreadyExists = 6
)

// surface carries the run token and the subjects shared by the sections.
type surface struct {
	*e2e
	token  string
	caseID string
}

// code is an upper-case reference code unique to this run.
func (s *surface) code(prefix string) string {
	return prefix + "_" + strings.ToUpper(s.token)
}

// missing is the not-found path of a resource under prefix (a random id).
func missing(prefix string) string {
	return prefix + "/" + uuid.NewString()
}

// catalogues creates, renames and deactivates one entry of every reference
// catalogue, and lists them.
func (s *surface) catalogues() {
	for _, path := range []string{"/api/organization-categories", "/api/case-types", "/api/document-types", "/api/org-unit-types", "/api/task-types", "/api/thing-types", "/api/retention-policies"} {
		code := s.code("E2E")
		body := map[string]any{"code": code, "label": "Catalogue E2E", "reason": "test"}
		switch path {
		case "/api/case-types":
			body["businessRefNamespace"] = "E2E" + strings.ToUpper(s.token[:4])
		case "/api/retention-policies":
			body["durationYears"], body["finalDisposition"] = 3, "FINAL_DISPOSITION_REVIEW"
		}
		s.ok("POST", path, body)
		s.fails(codeAlreadyExists, "POST", path, body)
		s.ok("PATCH", path+"/"+code, map[string]any{"label": "Catalogue E2E renommé", "isActive": false, "reason": "test"})
		all := s.ok("GET", path, nil)
		if len(all) == 0 {
			s.t.Fatalf("GET %s: empty reply", path)
		}
		s.fails(codeNotFound, "PATCH", path+"/NO_SUCH_CODE", map[string]any{"label": "x", "reason": "test"})
	}
	s.ok("GET", "/api/relationship-types", nil)
	s.caseTypeDefaults()
	s.strictJSON()
	s.sorting()
}

// caseTypeDefaults covers the default access of a case type (GLD-050).
func (s *surface) caseTypeDefaults() {
	code := s.code("E2EDEF")
	s.ok("POST", "/api/case-types", map[string]any{"code": code, "label": "Défauts E2E", "defaultConfidentialityLevel": 2, "reason": "test"})
	set := s.ok("POST", "/api/case-types/"+code+"/default-grants", map[string]any{
		"grants": []any{map[string]any{"granteeKind": "GRANTEE_KIND_CREATOR_UNITS", "level": "PERMISSION_CONTRIBUTE"}}, "reason": "modèle",
	})
	if grants := list(set["caseType"].(map[string]any), "defaultGrants"); len(grants) != 1 {
		s.t.Fatalf("the template is returned: %v", set)
	}
	s.fails(codeNotFound, "POST", "/api/case-types/NO_SUCH_CODE/default-grants", map[string]any{"reason": "x"})
	s.fails(codeInvalidArgument, "POST", "/api/case-types/"+code+"/default-grants", map[string]any{
		"grants": []any{map[string]any{"granteeKind": "GRANTEE_KIND_GROUP", "granteeId": uuid.NewString(), "level": "PERMISSION_READ"}},
	})
	s.fails(codeInvalidArgument, "POST", "/api/subjects/"+uuid.NewString()+"/grants", map[string]any{
		"granteeKind": "GRANTEE_KIND_CREATOR_UNITS", "granteeId": "x", "level": "PERMISSION_READ", "reason": "x",
	})
	created := s.ok("POST", "/api/cases", map[string]any{"caseTypeCode": code, "title": "Défauts " + s.token})
	if lvl, _ := created["case"].(map[string]any)["recordMetadata"].(map[string]any)["confidentialityLevel"].(float64); lvl != 2 {
		s.t.Fatalf("the type's minimum confidentiality applies: %v", created)
	}
}

// sorting calls every sorted list once and refuses an unknown sort field (GLD-055, GLD-056).
func (s *surface) sorting() {
	for _, path := range []string{
		"/api/cases/search?orderBy=title%20desc", "/api/cases/search?orderBy=business_ref",
		"/api/documents/search?orderBy=official_date%20desc", "/api/actors/search?orderBy=category",
		"/api/things/search?orderBy=thing_type", "/api/tasks/mine?orderBy=due_at%20desc",
		"/api/reference-changes?orderBy=code%20desc",
		"/api/reference-changes?catalogue=letter_template",
	} {
		s.ok("GET", path, nil)
	}
	s.fails(codeInvalidArgument, "GET", "/api/cases/search?orderBy=owner", nil)
	s.fails(codeInvalidArgument, "GET", "/api/cases/search?orderBy=title%20sideways", nil)
	s.fails(codeInvalidArgument, "GET", "/api/reference-changes?orderBy=reason", nil)
}

// strictJSON checks that a body naming an unknown field is refused on both
// surfaces (GLD-050) instead of being applied without it.
func (s *surface) strictJSON() {
	s.fails(codeInvalidArgument, "POST", "/api/cases", map[string]any{
		"caseTypeCode": "GENERIC_REQUEST", "title": "Faute de frappe", "initialGovernance": map[string]any{"confidentialityLevl": 2},
	})
	// a route with path parameters decodes the body on another path (GLD-065)
	id := str(s.ok("POST", "/api/cases", map[string]any{"caseTypeCode": "GENERIC_REQUEST", "title": "Chemin " + s.token}), "case", "subjectRef", "id")
	s.fails(codeInvalidArgument, "PATCH", "/api/cases/"+id, map[string]any{"titl": "faute"})
	s.fails(codeInvalidArgument, "POST", "/api/cases/"+id+"/transition", map[string]any{"target": "CASE_STATUS_CLOSED"})
	req, err := http.NewRequest("POST", s.admin.URL+"/goeland.v1.CaseService/ListCaseTypes", strings.NewReader(`{"onlyActive":true,"onlyActiv":true}`))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	if r := s.send(req); r.status != http.StatusBadRequest || r.body["code"] != "invalid_argument" {
		s.t.Fatalf("an unknown field on the Connect path: HTTP %d %v", r.status, r.body)
	}
}

// core covers subjects, business references, lookups, relationships and users.
func (s *surface) core() {
	subject := s.ok("POST", "/api/subjects", map[string]any{"kind": "SUBJECT_KIND_CASE", "displayLabel": "Sujet E2E " + s.token})
	id := str(subject, "subjectRef", "id")
	s.ok("GET", "/api/subjects/"+id, nil)
	if reads := list(s.ok("GET", "/api/access-audit-events?subjectId="+id+"&action=READ&outcome=GRANTED", nil), "events"); len(reads) != 1 {
		s.t.Fatalf("GetSubjectRef is a detail read, recorded in the access log: %v", reads)
	}
	s.fails(codeNotFound, "GET", missing("/api/subjects"), nil)
	ref := "E2E-" + s.token
	s.ok("POST", "/api/subjects/"+id+"/business-ref", map[string]any{"businessRef": map[string]any{"namespace": "E2E", "value": ref}, "reason": "test"})
	found := s.ok("GET", "/api/subjects:lookup?businessRef="+ref+"&namespace=E2E", nil)
	if len(list(found, "subjectRefs")) != 1 {
		s.t.Fatalf("lookup by business reference: %v", found)
	}
	searched := s.ok("GET", "/api/subjects:search?query="+ref+"&kinds=SUBJECT_KIND_CASE&kinds=SUBJECT_KIND_ACTOR&limitPerKind=3", nil)
	if groups := list(searched, "groups"); len(groups) != 2 || len(list(groups[0].(map[string]any), "subjects")) != 1 {
		s.t.Fatalf("global search by business reference, one group per kind: %v", searched)
	}
	s.fails(codeInvalidArgument, "GET", "/api/subjects:search?query=x&kinds=SUBJECT_KIND_UNSPECIFIED", nil)

	s.caseID = str(s.ok("POST", "/api/cases", map[string]any{"caseTypeCode": "GENERIC_REQUEST", "title": "Surface " + s.token}), "case", "subjectRef", "id")
	other := str(s.ok("POST", "/api/cases", map[string]any{"caseTypeCode": "GENERIC_REQUEST", "title": "Liée " + s.token}), "case", "subjectRef", "id")
	all := len(list(s.ok("GET", "/api/cases/search?query="+s.token, nil), "cases"))
	caller := str(s.ok("GET", "/api/me", nil), "user", "id")
	if found := s.ok("GET", "/api/cases/search?query="+s.token+"&openedFrom=2000-01-01&createdTo=2999-12-31&createdBy="+caller, nil); len(list(found, "cases")) != all {
		s.t.Fatalf("the period and creator filters keep the %d cases of the caller: %v", all, found)
	}
	if found := s.ok("GET", "/api/cases/search?query="+s.token+"&createdBy=nobody", nil); len(list(found, "cases")) != 0 {
		s.t.Fatalf("the creator filter keeps no case of another creator: %v", found)
	}
	s.fails(codeInvalidArgument, "GET", "/api/cases/search?createdFrom=2026-02-30", nil)
	s.fails(codeInvalidArgument, "GET", "/api/documents/search?officialFrom=2026-04-01&officialTo=2026-03-31", nil)
	link := func() string {
		return str(s.ok("POST", "/api/relationships", map[string]any{"sourceSubjectId": s.caseID, "targetSubjectId": other, "relationshipTypeCode": "CASE_RELATED_TO_CASE"}), "relationship", "id")
	}
	ended := link()
	s.ok("POST", "/api/relationships/"+ended+"/end", map[string]any{"reason": "terminée"})
	mistaken := link()
	s.ok("DELETE", "/api/relationships/"+mistaken+"?reason=erreur", nil)
	s.fails(codeNotFound, "POST", missing("/api/relationships")+"/end", map[string]any{"reason": "x"})
	rels := s.ok("GET", "/api/subjects/"+s.caseID+"/relationships?outgoing=true", nil)
	if len(list(rels, "relationships")) == 0 {
		s.t.Fatalf("relationships listed: %v", rels)
	}
	if both := s.ok("GET", "/api/subjects/"+s.caseID+"/relationships?bothDirections=true&orderBy=target%20desc", nil); len(list(both, "relationships")) < len(list(rels, "relationships")) {
		s.t.Fatalf("both directions sorted (GLD-056): %v", both)
	}
	s.fails(codeInvalidArgument, "GET", "/api/subjects/"+s.caseID+"/relationships?orderBy=deleted_at", nil)
	// relationship groups (GLD-063): counted, then opened with filters and details
	summary := s.ok("GET", "/api/subjects/"+s.caseID+"/relationship-summary", nil)
	if groups := list(summary, "groups"); len(groups) != 1 || str(groups[0], "relationshipType", "roleLabel") != "Affaire liée" {
		s.t.Fatalf("relationship summary: %v", summary)
	}
	s.fails(codeNotFound, "GET", missing("/api/subjects")+"/relationship-summary", nil)
	opened := s.ok("GET", "/api/subjects/"+s.caseID+"/relationships?outgoing=true&relationshipTypeCode=CASE_RELATED_TO_CASE&includeDetails=true&otherCaseStatus=open&otherTypeCode=GENERIC_REQUEST&otherYearFrom=2020", nil)
	if rows := list(opened, "relationships"); len(rows) != 1 || str(rows[0], "otherDetail", "caseStatus") != "OPEN" {
		s.t.Fatalf("a group opened with filters and details: %v", opened)
	}
	s.fails(codeInvalidArgument, "GET", "/api/subjects/"+s.caseID+"/relationships?otherCaseStatus=maybe", nil)

	me := s.ok("GET", "/api/me", nil)
	userID := str(me, "user", "id")
	users := s.ok("GET", "/api/users:batchGet?userIds="+url.QueryEscape(userID), nil)
	if len(list(users, "users")) != 1 {
		s.t.Fatalf("batch get users: %v", users)
	}
	s.ok("GET", "/api/users/search?query=Admin", nil)
	s.roles(userID)
}

// roles covers the application roles (GLD-047): the administrator's own ADMIN
// role and scope, a grant and a revocation of the writer, and the refusals.
func (s *surface) roles(adminID string) {
	me := s.ok("GET", "/api/me", nil)
	scopes := list(me, "scopes")
	if !slices.Contains(list(me, "user", "roles"), any("ADMIN")) || !slices.Contains(scopes, any("goeland:admin")) {
		s.t.Fatalf("the bootstrap administrator holds ADMIN and goeland:admin: %v", me)
	}
	if len(list(s.ok("GET", "/api/app-roles", nil), "roles")) == 0 {
		s.t.Fatal("the role catalogue is listed")
	}
	holders := s.ok("GET", "/api/app-roles/ADMIN/holders", nil)
	if !slices.ContainsFunc(list(holders, "users"), func(u any) bool { return str(u, "id") == adminID }) {
		s.t.Fatalf("the administrator is among the holders: %v", holders)
	}
	writer := str(s.call(s.writer, writerToken, "GET", "/api/me", nil).body, "user", "id")
	s.expect(s.call(s.writer, writerToken, "POST", "/api/users/"+writer+"/roles", map[string]any{"roleCode": "ADMIN", "reason": "moi-même"}),
		codePermissionDenied, "a writer cannot grant roles")
	s.ok("POST", "/api/users/"+writer+"/roles", map[string]any{"roleCode": "ADMIN", "reason": "suppléance"})
	s.fails(codeAlreadyExists, "POST", "/api/users/"+writer+"/roles", map[string]any{"roleCode": "ADMIN", "reason": "encore"})
	s.ok("POST", "/api/users/"+writer+"/roles/ADMIN/revoke", map[string]any{"reason": "fin de suppléance"})
	s.fails(codeNotFound, "POST", "/api/users/"+writer+"/roles/ADMIN/revoke", map[string]any{"reason": "encore"})
	if status := s.ok("GET", "/api/outbox", nil); status["maxAttempts"] != float64(10) || status["retentionDays"] != float64(7) {
		s.t.Fatalf("outbox status with its settings: %v", status)
	}
	s.expect(s.call(s.writer, writerToken, "GET", "/api/outbox", nil), codePermissionDenied, "the outbox is for administrators")
	s.ok("POST", "/api/outbox:replay", map[string]any{"allFailed": true})
	s.fails(codeInvalidArgument, "POST", "/api/outbox:replay", map[string]any{})
	history := s.ok("GET", "/api/users/"+writer+"/roles?includeRevoked=true", nil)
	if len(list(history, "roles")) != 1 || str(list(history, "roles")[0], "revokedBy") == "" {
		s.t.Fatalf("the revoked assignment is kept as history: %v", history)
	}
	s.fails(codeNotFound, "POST", "/api/users/it-never-seen/roles", map[string]any{"roleCode": "ADMIN", "reason": "x"})
}

// actors covers read, search, update and deletion of an organization.
func (s *surface) actors() {
	id := str(s.ok("POST", "/api/actors", map[string]any{
		"actorKind": "ACTOR_KIND_ORGANIZATION", "displayName": "Surface SA " + s.token, "organization": map[string]any{"legalName": "Surface SA " + s.token},
	}), "actor", "subjectRef", "id")
	s.ok("GET", "/api/actors/"+id, nil)
	s.fails(codeNotFound, "GET", missing("/api/actors"), nil)
	s.ok("PATCH", "/api/actors/"+id, map[string]any{"displayName": "Surface Sàrl " + s.token, "isActive": true, "reason": "test"})
	// an empty display name keeps the current one (GLD-005); person details on an organization are refused (GLD-004)
	if got := str(s.ok("PATCH", "/api/actors/"+id, map[string]any{"isActive": true}), "actor", "displayName"); got != "Surface Sàrl "+s.token {
		s.t.Fatalf("an update without display name keeps it: %q", got)
	}
	s.fails(codeInvalidArgument, "PATCH", "/api/actors/"+id, map[string]any{"person": map[string]any{"lastName": "Muster"}})
	found := s.ok("GET", "/api/actors/search?query="+s.token, nil)
	if len(list(found, "actors")) != 1 {
		s.t.Fatalf("actor search: %v", found)
	}
	s.ok("DELETE", "/api/actors/"+id+"?reason=test", nil)
	s.fails(codeNotFound, "DELETE", missing("/api/actors")+"?reason=test", nil)
}

// cases covers read, search and deletion of a case.
func (s *surface) cases() {
	s.ok("GET", "/api/cases/"+s.caseID, nil)
	s.fails(codeNotFound, "GET", missing("/api/cases"), nil)
	s.fails(codeInvalidArgument, "GET", "/api/cases/search?querry=typo", nil) // GLD-043: 400, not 500
	found := s.ok("GET", "/api/cases/search?query=Surface+"+s.token, nil)
	if len(list(found, "cases")) == 0 {
		s.t.Fatalf("case search: %v", found)
	}
	doomed := str(s.ok("POST", "/api/cases", map[string]any{"caseTypeCode": "GENERIC_REQUEST", "title": "Supprimée " + s.token}), "case", "subjectRef", "id")
	s.ok("DELETE", "/api/cases/"+doomed+"?reason=test", nil)
}

// things covers read, update, search and deletion of a parcel.
func (s *surface) things() {
	e0 := 2_540_000 + float64(rand.IntN(1000))*10
	id := str(s.ok("POST", "/api/things", map[string]any{
		"thingTypeCode": "PARCEL", "geometryGeojson": square(e0, 1_155_000, 40),
		"parcel": map[string]any{"communeOfs": 5586, "parcelNumber": fmt.Sprintf("S%s", s.token)},
	}), "thing", "subjectRef", "id")
	s.ok("GET", "/api/things/"+id, nil)
	s.fails(codeNotFound, "GET", missing("/api/things"), nil)
	s.ok("PATCH", "/api/things/"+id, map[string]any{
		"name": "Parcelle surface", "description": "Parcelle mise à jour", "geometryGeojson": square(e0, 1_155_000, 40),
		"parcel": map[string]any{"communeOfs": 5586, "parcelNumber": fmt.Sprintf("S%s", s.token)}, "reason": "test",
	})
	bbox := fmt.Sprintf("%g,1154990,%g,1155050", e0-10, e0+50)
	found := s.ok("GET", "/api/things/search?bbox="+url.QueryEscape(bbox), nil)
	if len(list(found, "things")) == 0 {
		s.t.Fatalf("thing search by bbox: %v", found)
	}
	s.ok("DELETE", "/api/things/"+id+"?reason=test", nil)
}

// documents covers versions, metadata, finalization, integrity and content verification,
// search, links and deletion.
func (s *surface) documents() {
	sc := &scenario{e2e: s.e2e}
	blob, _ := sc.upload("%PDF surface v1 " + s.token)
	id := str(s.ok("POST", "/api/documents", map[string]any{"documentTypeCode": "PLAN", "title": "Plan surface " + s.token, "contentBlobId": blob}), "document", "subjectRef", "id")
	s.ok("GET", "/api/documents/"+id, nil)
	s.fails(codeNotFound, "GET", missing("/api/documents"), nil)
	if r := s.call(s.admin, adminToken, "GET", "/api/documents/"+id+"/content", nil); r.status != 200 {
		s.t.Fatalf("download the current version: HTTP %d", r.status)
	}
	if r := s.call(s.admin, adminToken, "GET", missing("/api/documents")+"/content", nil); r.status != 404 {
		s.t.Fatalf("download an unknown document: HTTP %d", r.status)
	}
	if r := s.call(s.admin, adminToken, "GET", "/api/documents/"+id+"/content?ref=internal://x", nil); r.status != 400 {
		s.t.Fatalf("a raw storage reference is refused: HTTP %d", r.status)
	}
	s.ok("PATCH", "/api/documents/"+id, map[string]any{"title": "Plan surface révisé " + s.token, "reason": "test"})
	second, _ := sc.upload("%PDF surface v2 " + s.token)
	s.ok("POST", "/api/documents/"+id+"/versions", map[string]any{"contentBlobId": second, "reason": "nouvelle version"})
	author := str(s.ok("POST", "/api/actors", map[string]any{
		"actorKind": "ACTOR_KIND_PERSON", "person": map[string]any{"lastName": "Auteur " + s.token, "firstName": "Ada"},
	}), "actor", "subjectRef", "id")
	s.ok("POST", "/api/documents/"+id+"/links", map[string]any{"targetSubjectId": author, "relationshipTypeCode": "DOCUMENT_AUTHORED_BY_ACTOR"})
	s.ok("POST", "/api/relationships", map[string]any{"sourceSubjectId": s.caseID, "targetSubjectId": id, "relationshipTypeCode": "CASE_HAS_DOCUMENT"})
	found := s.ok("GET", "/api/documents/search?caseId="+s.caseID, nil)
	if len(list(found, "documents")) != 1 {
		s.t.Fatalf("documents of the case: %v", found)
	}
	s.ok("POST", "/api/documents/"+id+"/finalize", map[string]any{"reason": "définitif"})
	integrity := s.ok("GET", "/api/documents/"+id+"/integrity", nil)
	if len(integrity) == 0 {
		s.t.Fatalf("integrity report: %v", integrity)
	}
	verified := s.ok("POST", "/api/documents/"+id+"/verify-content", map[string]any{})
	if verified["outcome"] != "CONTENT_VERIFICATION_OUTCOME_VERIFIED" || verified["verifiedAt"] == nil {
		s.t.Fatalf("probative verification of the stored bytes: %v", verified)
	}
	s.fails(codeNotFound, "POST", missing("/api/documents")+"/verify-content", map[string]any{})
	s.ok("DELETE", "/api/documents/"+id+"?reason=test", nil)
}

// orgUnits covers the tree, search, read, update and dissolution.
func (s *surface) orgUnits() {
	id := str(s.ok("POST", "/api/org-units", map[string]any{"orgUnitTypeCode": "SERVICE", "label": "Unité surface " + s.token, "abbreviation": "SRF"}), "orgUnit", "subjectRef", "id")
	s.ok("GET", "/api/org-units", nil)
	s.ok("GET", "/api/org-units/"+id, nil)
	s.fails(codeNotFound, "GET", missing("/api/org-units"), nil)
	s.ok("PATCH", "/api/org-units/"+id, map[string]any{"orgUnitTypeCode": "SERVICE", "label": "Unité surface renommée " + s.token, "abbreviation": "SRF", "reason": "test"})
	found := s.ok("GET", "/api/org-units/search?query=surface+renommée+"+s.token, nil)
	if len(list(found, "units")) != 1 {
		s.t.Fatalf("org unit search: %v", found)
	}
	s.ok("POST", "/api/org-units/"+id+"/dissolve", map[string]any{"reason": "réorganisation"})
}

// tasksAndCirculations covers task listing, update, start and cancel, the
// timeline entry read, lock and withdraw, and circulation listing and cancel.
func (s *surface) tasksAndCirculations() {
	me := str(s.ok("GET", "/api/me", nil), "user", "id")
	task := str(s.ok("POST", "/api/cases/"+s.caseID+"/tasks", map[string]any{"taskTypeCode": "DOCUMENT_CHECK", "title": "Tâche surface", "assigneeUserId": me}), "task", "id")
	s.ok("PATCH", "/api/tasks/"+task, map[string]any{"taskTypeCode": "DOCUMENT_CHECK", "title": "Tâche surface révisée", "reason": "test"})
	s.ok("POST", "/api/tasks/"+task+"/start", map[string]any{})
	if len(list(s.ok("GET", "/api/cases/"+s.caseID+"/tasks?statuses=TASK_STATUS_IN_PROGRESS", nil), "tasks")) != 1 {
		s.t.Fatal("the started task is listed by status")
	}
	if len(list(s.ok("GET", "/api/tasks/mine?includeUnits=true", nil), "tasks")) == 0 {
		s.t.Fatal("the assigned task is in \"my tasks\"")
	}
	s.ok("POST", "/api/tasks/"+task+"/cancel", map[string]any{"reason": "inutile"})
	s.fails(codeNotFound, "POST", missing("/api/tasks")+"/start", map[string]any{})

	entry := func() string {
		return str(s.ok("POST", "/api/cases/"+s.caseID+"/timeline", map[string]any{"entryType": "TIMELINE_ENTRY_TYPE_COMMENT", "body": "Note surface"}), "entry", "id")
	}
	locked := entry()
	s.ok("GET", "/api/timeline-entries/"+locked, nil)
	s.fails(codeNotFound, "GET", missing("/api/timeline-entries"), nil)
	s.ok("POST", "/api/timeline-entries/"+locked+"/lock", map[string]any{"reason": "archivage"})
	withdrawn := entry()
	sc := &scenario{e2e: s.e2e}
	blob, _ := sc.upload("%PDF surface cité " + s.token)
	doc := str(s.ok("POST", "/api/documents", map[string]any{"documentTypeCode": "PLAN", "title": "Cité " + s.token, "contentBlobId": blob}), "document", "subjectRef", "id")
	s.ok("POST", "/api/timeline-entries/"+withdrawn+"/documents", map[string]any{"documentId": doc})
	s.ok("DELETE", "/api/timeline-entries/"+withdrawn+"/documents/"+doc, nil)
	s.ok("POST", "/api/timeline-entries/"+withdrawn+"/withdraw", map[string]any{"reason": "doublon"})

	circ := str(s.ok("POST", "/api/cases/"+s.caseID+"/circulations", map[string]any{
		"title": "Circulation surface", "recipients": []map[string]any{{"assigneeUserId": me}},
	}), "circulation", "id")
	if len(list(s.ok("GET", "/api/cases/"+s.caseID+"/circulations", nil), "circulations")) != 1 {
		s.t.Fatal("the circulation is listed on its case")
	}
	s.ok("POST", "/api/circulations/"+circ+"/cancel", map[string]any{"reason": "retirée"})
	s.fails(codeNotFound, "POST", missing("/api/circulations")+"/cancel", map[string]any{"reason": "x"})
	s.proposals()
}

// proposals covers the AI proposals (GLD-030) an HTTP client may reach: the
// lists, and the refusals. Only an agent proposes (the MCP endpoint, driven by
// TestDemoSeed), so every Propose RPC answers PERMISSION_DENIED here, and an
// unknown proposal is not found.
func (s *surface) proposals() {
	if len(list(s.ok("GET", "/api/cases/"+s.caseID+"/proposals?pendingOnly=true", nil), "proposals")) != 0 {
		s.t.Fatal("a case without an agent has no proposal")
	}
	s.ok("GET", "/api/proposals/mine", nil)
	task := map[string]any{"task": map[string]any{"taskTypeCode": "OTHER", "title": "Proposée par un client HTTP"}}
	s.fails(codePermissionDenied, "POST", "/api/cases/"+s.caseID+"/proposals/task", task)
	link := map[string]any{"relationship": map[string]any{"relationshipTypeCode": "CASE_HAS_DOCUMENT", "sourceSubjectId": s.caseID, "targetSubjectId": uuid.NewString()}}
	s.fails(codePermissionDenied, "POST", "/api/cases/"+s.caseID+"/proposals/relationship", link)
	s.fails(codePermissionDenied, "POST", missing("/api/circulation-recipients")+"/proposals", map[string]any{"response": "CIRCULATION_RESPONSE_FAVORABLE"})
	s.fails(codeNotFound, "GET", missing("/api/proposals"), nil)
	s.fails(codeNotFound, "POST", missing("/api/proposals")+"/accept", map[string]any{})
	s.fails(codeNotFound, "POST", missing("/api/proposals")+"/reject", map[string]any{"reason": "x"})
}

// access covers the grants and groups (GLD-048) and their enforcement in the
// adapters: the writer reads a public case, is refused a confidential one,
// edits only once granted MANAGE and deletes only with FULL_CONTROL.
func (s *surface) access() {
	writer := str(s.call(s.writer, writerToken, "GET", "/api/me", nil).body, "user", "id")
	asWriter := func(method, path string, body any) reply { return s.call(s.writer, writerToken, method, path, body) }

	open := str(s.ok("POST", "/api/cases", map[string]any{"caseTypeCode": "GENERIC_REQUEST", "title": "Accès " + s.token}), "case", "subjectRef", "id")
	secret := str(s.ok("POST", "/api/cases", map[string]any{
		"caseTypeCode": "GENERIC_REQUEST", "title": "Confidentielle " + s.token, "initialGovernance": map[string]any{"confidentialityLevel": 2},
	}), "case", "subjectRef", "id")
	if r := asWriter("GET", "/api/cases/"+open, nil); r.status != 200 {
		s.t.Fatalf("a public case is readable by everyone: %v", r.body)
	}
	s.expect(asWriter("GET", "/api/cases/"+secret, nil), codePermissionDenied, "a confidential case needs a grant")
	s.readFilters(asWriter, secret)
	s.expect(asWriter("PATCH", "/api/cases/"+open, map[string]any{"title": "Réécrit"}), codePermissionDenied, "editing with READ")
	s.accessAudit(asWriter, open, secret, writer)
	s.myActivity(asWriter, open, secret)
	if lvl := str(asWriter("GET", "/api/subjects/"+open+"/access", nil).body, "access", "level"); lvl != "PERMISSION_READ" {
		s.t.Fatalf("the writer's baseline is READ: %s", lvl)
	}

	granted := s.ok("POST", "/api/subjects/"+open+"/grants", map[string]any{
		"granteeKind": "GRANTEE_KIND_USER", "granteeId": writer, "level": "PERMISSION_MANAGE", "reason": "co-gestion",
	})
	if r := asWriter("PATCH", "/api/cases/"+open, map[string]any{"title": "Réécrit avec MANAGE " + s.token}); r.status != 200 {
		s.t.Fatalf("editing with MANAGE: %v", r.body)
	}
	s.expect(asWriter("DELETE", "/api/cases/"+open+"?reason=x", nil), codePermissionDenied, "deleting needs FULL_CONTROL")
	s.expect(asWriter("POST", "/api/subjects/"+open+"/grants", map[string]any{
		"granteeKind": "GRANTEE_KIND_USER", "granteeId": writer, "level": "PERMISSION_FULL_CONTROL", "reason": "moi",
	}), codePermissionDenied, "granting needs FULL_CONTROL")
	if len(list(s.ok("GET", "/api/subjects/"+open+"/grants?includeRevoked=true", nil), "grants")) < 2 {
		s.t.Fatal("the creator's and the writer's grants are listed")
	}
	s.ok("POST", "/api/grants/"+str(granted, "grant", "id")+"/revoke", map[string]any{"reason": "fin"})
	s.fails(codeNotFound, "POST", missing("/api/grants")+"/revoke", map[string]any{"reason": "x"})
	s.groups(writer)
	s.registerUser()
}

// readFilters covers GLD-049 over HTTP: a confidential case is found by its
// creator only, and a confidential document's content is refused to others.
func (s *surface) readFilters(asWriter func(method, path string, body any) reply, secret string) {
	search := "/api/cases/search?query=Confidentielle+" + s.token
	if n := len(list(s.ok("GET", search, nil), "cases")); n != 1 {
		s.t.Fatalf("the creator finds its confidential case: %d", n)
	}
	if r := asWriter("GET", search, nil); r.status != 200 || len(list(r.body, "cases")) != 0 {
		s.t.Fatalf("another user does not find it: %v", r.body)
	}
	sc := &scenario{e2e: s.e2e}
	blob, _ := sc.upload("%PDF confidentiel " + s.token)
	doc := str(s.ok("POST", "/api/documents", map[string]any{
		"documentTypeCode": "PLAN", "title": "Plan confidentiel " + s.token, "contentBlobId": blob, "linkToCaseId": secret,
	}), "document", "subjectRef", "id")
	if r := asWriter("GET", "/api/documents/"+doc+"/content", nil); r.status != 403 {
		s.t.Fatalf("the content of a confidential document needs READ: HTTP %d", r.status)
	}
	s.citedLabels(asWriter, doc)
}

// citedLabels covers GLD-070 over HTTP: a public case's timeline cites a
// confidential document; its creator sees the title, another reader of the
// case sees the citation without it.
func (s *surface) citedLabels(asWriter func(method, path string, body any) reply, doc string) {
	open := str(s.ok("POST", "/api/cases", map[string]any{"caseTypeCode": "GENERIC_REQUEST", "title": "Citation " + s.token}), "case", "subjectRef", "id")
	entry := str(s.ok("POST", "/api/cases/"+open+"/timeline", map[string]any{
		"entryType": "TIMELINE_ENTRY_TYPE_COMMENT", "body": "Voir le plan", "documentIds": []string{doc},
	}), "entry", "id")
	s.ok("POST", "/api/timeline-entries/"+entry+"/validate", map[string]any{})
	cited := func(r reply) map[string]any {
		entries := list(r.body, "entries")
		if r.status != 200 || len(entries) != 1 || len(list(entries[0], "documents")) != 1 {
			s.t.Fatalf("the entry and its cited document are listed: %v", r.body)
		}
		return list(entries[0], "documents")[0].(map[string]any)
	}
	if d := cited(s.call(s.admin, adminToken, "GET", "/api/cases/"+open+"/timeline", nil)); str(d, "documentLabel") == "" {
		s.t.Fatalf("the creator sees the cited document's title: %v", d)
	}
	if d := cited(asWriter("GET", "/api/cases/"+open+"/timeline", nil)); str(d, "documentLabel") != "" || str(d, "documentId") != doc {
		s.t.Fatalf("another reader sees the citation without the title: %v", d)
	}
	if d := asWriter("GET", "/api/timeline-entries/"+entry, nil); str(list(d.body, "entry", "documents")[0], "documentLabel") != "" {
		s.t.Fatalf("the entry read hides the title too: %v", d.body)
	}
}

// accessAudit covers the access log (GLD-033, GLD-089) over HTTP: reads of a
// case are recorded, granted or denied, whatever its confidentiality, and so is
// a refused change; the whole log is read by an administrator, a subject's log
// by anyone who may read the subject.
func (s *surface) accessAudit(asWriter func(method, path string, body any) reply, open, secret, writer string) {
	s.ok("GET", "/api/cases/"+secret, nil)
	events := list(s.ok("GET", "/api/access-audit-events?subjectId="+secret+"&action=READ", nil), "events")
	outcomes := map[string]bool{}
	for _, e := range events {
		outcomes[str(e, "outcome")] = true
	}
	if !outcomes["GRANTED"] || !outcomes["DENIED"] {
		s.t.Fatalf("the creator's read and the writer's refusal are recorded: %v", events)
	}
	refused := list(s.ok("GET", "/api/access-audit-events?userId="+writer+"&outcome=DENIED&orderBy=occurred_at", nil), "events")
	if len(refused) == 0 || str(refused[0], "subjectKind") != "SUBJECT_KIND_CASE" {
		s.t.Fatalf("the writer's refusals are listed by reader and outcome: %v", refused)
	}
	s.expect(asWriter("GET", "/api/access-audit-events", nil), codePermissionDenied, "the whole log needs goeland:admin")
	s.expect(asWriter("GET", "/api/access-audit-events?subjectId="+secret, nil), codePermissionDenied, "a subject's log needs READ on it")
	actions := map[string]string{}
	for _, e := range list(asWriter("GET", "/api/access-audit-events?subjectId="+open, nil).body, "events") {
		if str(e, "userId") == writer {
			actions[str(e, "action")] = str(e, "outcome")
		}
	}
	if actions["READ"] != "GRANTED" || actions["WRITE_DENIED"] != "DENIED" {
		s.t.Fatalf("a reader of a public case sees its log: the writer's read and refused change: %v", actions)
	}
	s.ok("GET", "/api/cases/"+open, nil)
	s.ok("GET", "/api/cases/"+open, nil)
	reads := 0
	for _, e := range list(s.ok("GET", "/api/access-audit-events?subjectId="+open+"&action=READ&outcome=GRANTED", nil), "events") {
		if str(e, "userId") != writer {
			reads++
		}
	}
	if reads != 1 {
		s.t.Fatalf("a read repeated within 15 minutes is recorded once: %d", reads)
	}
	s.fails(codeInvalidArgument, "GET", "/api/access-audit-events?orderBy=user_id", nil)
}

// myActivity covers the my_activity filter of the lists (GLD-088): the writer
// finds the public case it consulted, with the date, not the confidential one
// it was refused, and a list without the filter carries no activity.
func (s *surface) myActivity(asWriter func(method, path string, body any) reply, open, secret string) {
	res := asWriter("GET", "/api/cases/search?myActivity=true&pageSize=200", nil)
	ids := map[string]bool{}
	for _, c := range list(res.body, "cases") {
		ids[str(c, "subjectRef", "id")] = true
	}
	if res.status != 200 || !ids[open] || ids[secret] {
		s.t.Fatalf("the writer's cases are those it consulted, never one refused: %v", res.body)
	}
	viewed := false
	for _, a := range list(res.body, "myActivity") {
		if str(a, "subjectId") == open && str(a, "lastViewedAt") != "" {
			viewed = true
		}
	}
	if !viewed {
		s.t.Fatalf("the consultation date comes with the list: %v", res.body["myActivity"])
	}
	if len(list(asWriter("GET", "/api/cases/search?pageSize=5", nil).body, "myActivity")) != 0 {
		s.t.Fatal("a list without my_activity carries no activity")
	}
	for _, path := range []string{"/api/documents/search", "/api/things/search", "/api/actors/search"} {
		s.ok("GET", path+"?myActivity=true&orderBy=my_activity", nil)
	}
}

// registerUser covers the pre-registration of an employee (GLD-093): an
// administrator registers a user who has not signed in, then may give them a
// role at once; the writer may not, a known or malformed id is refused.
func (s *surface) registerUser() {
	id := strconv.FormatInt(800_000_000_000+time.Now().UnixNano()%1_000_000_000, 10)
	body := map[string]any{"userId": id, "displayName": "Nouvel employé " + s.token, "email": "nouveau@example.org", "reason": "arrivée"}
	user := s.ok("POST", "/api/users", body)
	if str(user, "user", "id") != id || str(user, "user", "firstSeenAt") != "" || str(user, "user", "registeredBy") == "" {
		s.t.Fatalf("a pre-registered user has not signed in yet: %v", user)
	}
	s.fails(codeAlreadyExists, "POST", "/api/users", body)
	s.fails(codeInvalidArgument, "POST", "/api/users", map[string]any{"userId": "abc", "displayName": "X", "reason": "r"})
	s.expect(s.call(s.writer, writerToken, "POST", "/api/users", body), codePermissionDenied, "users are registered by an administrator")
	s.ok("POST", "/api/users/"+id+"/roles", map[string]any{"roleCode": "RECORDS_MANAGER", "reason": "archiviste dès son arrivée"})
}

// groups covers the security group RPCs.
func (s *surface) groups(writer string) {
	id := str(s.ok("POST", "/api/groups", map[string]any{"name": "Commission " + s.token, "description": "Groupe de test"}), "group", "subjectRef", "id")
	s.fails(codeAlreadyExists, "POST", "/api/groups", map[string]any{"name": "Commission " + s.token})
	s.ok("PATCH", "/api/groups/"+id, map[string]any{"name": "Commission renommée " + s.token, "reason": "test"})
	s.ok("POST", "/api/groups/"+id+"/members", map[string]any{"userId": writer})
	group := s.ok("GET", "/api/groups/"+id, nil)
	if len(list(group, "members")) != 1 {
		s.t.Fatalf("the writer is a member: %v", group)
	}
	// The detail read of a group is in its access log, like any subject's (GLD-089).
	reads := 0
	for _, ev := range list(s.ok("GET", "/api/access-audit-events?subjectId="+id, nil), "events") {
		if m, ok := ev.(map[string]any); ok && m["action"] == "READ" {
			reads++
		}
	}
	if reads == 0 {
		s.t.Fatal("reading a group is logged in its access log")
	}
	if len(list(s.ok("GET", "/api/groups?query=renommée+"+s.token, nil), "groups")) != 1 {
		s.t.Fatal("the group is found by name")
	}
	// Groups and the members of groups and units are managed by administrators only (GLD-090).
	asWriter := func(method, path string, body any) reply { return s.call(s.writer, writerToken, method, path, body) }
	s.expect(asWriter("POST", "/api/groups", map[string]any{"name": "Groupe interdit " + s.token}), codePermissionDenied, "a group is created by an administrator")
	s.expect(asWriter("POST", "/api/groups/"+id+"/members", map[string]any{"userId": writer}), codePermissionDenied, "a member is added by an administrator")
	writerSubject := str(asWriter("GET", "/api/me", nil).body, "user", "subjectId")
	s.expect(asWriter("POST", "/api/relationships", map[string]any{
		"sourceSubjectId": writerSubject, "targetSubjectId": id, "relationshipTypeCode": "USER_MEMBER_OF_GROUP",
	}), codePermissionDenied, "a membership is linked by an administrator")
	s.ok("POST", "/api/groups/"+id+"/members/"+writer+"/remove", map[string]any{"reason": "départ"})
	s.ok("POST", "/api/groups/"+id+"/archive", map[string]any{"reason": "commission dissoute"})
	s.fails(codeNotFound, "GET", missing("/api/groups"), nil)
}

// retention covers the retention of a closed case (GLD-032): the case type's
// policy, the retention computed at closing, the legal hold, the due list and
// the application to already closed cases.
func (s *surface) retention() {
	code := s.code("E2ERET")
	s.ok("POST", "/api/case-types", map[string]any{"code": code, "label": "Conservation E2E", "reason": "test"})
	id := str(s.ok("POST", "/api/cases", map[string]any{"caseTypeCode": code, "title": "Conservation " + s.token}), "case", "subjectRef", "id")
	s.ok("POST", "/api/cases/"+id+"/transition", map[string]any{"targetStatus": "CASE_STATUS_CLOSED", "reason": "terminé"})
	s.fails(codeFailedPrecondition, "POST", "/api/case-types/"+code+"/apply-retention", map[string]any{"reason": "calendrier"})
	s.fails(codeInvalidArgument, "PATCH", "/api/case-types/"+code, map[string]any{"defaultRetentionPolicyCode": "NO_SUCH_POLICY", "reason": "x"})
	s.fails(codeInvalidArgument, "PATCH", "/api/case-types/"+code, map[string]any{"portalOpen": true, "reason": "no responsible unit"})
	s.ok("PATCH", "/api/case-types/"+code, map[string]any{"defaultRetentionPolicyCode": "EXAMPLE_DESTROY_5", "reason": "calendrier"})
	if applied := s.ok("POST", "/api/case-types/"+code+"/apply-retention", map[string]any{"reason": "calendrier"}); applied["applied"] != float64(1) {
		s.t.Fatalf("apply retention: %v", applied)
	}
	got := s.ok("GET", "/api/cases/"+id+"/retention", nil)
	if str(got, "current", "finalDisposition") != "FINAL_DISPOSITION_DESTROY" || str(got, "defaultPolicy", "code") != "EXAMPLE_DESTROY_5" {
		s.t.Fatalf("case retention: %v", got)
	}
	s.fails(codeNotFound, "GET", "/api/cases/"+uuid.NewString()+"/retention", nil)
	s.ok("POST", "/api/cases/"+id+"/retention-hold", map[string]any{"reason": "litige"})
	s.fails(codeAlreadyExists, "POST", "/api/cases/"+id+"/retention-hold", map[string]any{"reason": "encore"})
	s.ok("POST", "/api/cases/"+id+"/retention-hold/release", map[string]any{"reason": "litige clos"})
	s.fails(codeFailedPrecondition, "POST", "/api/cases/"+id+"/retention-hold/release", map[string]any{"reason": "encore"})
	s.fails(codeNotFound, "POST", "/api/cases/"+uuid.NewString()+"/retention-hold", map[string]any{"reason": "x"})
	due := s.ok("GET", "/api/retentions/due?dueOn=2099-12-31&finalDisposition=FINAL_DISPOSITION_DESTROY&pageSize=200", nil)
	if len(list(due, "retentions")) == 0 {
		s.t.Fatalf("due list: %v", due)
	}
	s.fails(codeInvalidArgument, "GET", "/api/retentions/due?dueOn=2026-02-30", nil)
	s.bordereaux()
}

// bordereaux covers the disposition bordereaux (GLD-032 step B1): a due case
// of a zero-year policy is proposed, decided by the writer (its creator, never
// the preparer) and transferred.
func (s *surface) bordereaux() {
	policy := s.code("E2EZERO")
	s.ok("POST", "/api/retention-policies", map[string]any{"code": policy, "label": "Immédiate", "durationYears": 0, "finalDisposition": "FINAL_DISPOSITION_ARCHIVE", "reason": "test"})
	code := s.code("E2EDUE")
	s.ok("POST", "/api/case-types", map[string]any{"code": code, "label": "Échue E2E", "defaultRetentionPolicyCode": policy, "reason": "test"})
	id := str(s.writerDo("POST", "/api/cases", map[string]any{"caseTypeCode": code, "title": "Versement " + s.token}), "case", "subjectRef", "id")
	s.writerDo("POST", "/api/cases/"+id+"/transition", map[string]any{"targetStatus": "CASE_STATUS_CLOSED", "reason": "terminé"})

	b := s.ok("POST", "/api/disposition-bordereaux", map[string]any{"finalDisposition": "FINAL_DISPOSITION_ARCHIVE", "reason": "versement", "caseIds": []string{id}})
	bid := str(b, "bordereau", "id")
	item := str(list(b["bordereau"].(map[string]any), "items")[0], "id")
	s.fails(codeInvalidArgument, "POST", "/api/disposition-bordereaux", map[string]any{"finalDisposition": "FINAL_DISPOSITION_REVIEW", "reason": "x", "caseIds": []string{id}})
	s.fails(codePermissionDenied, "POST", "/api/disposition-items/"+item+"/decide", map[string]any{"approve": true, "reason": "préparateur"})
	s.fails(codeFailedPrecondition, "POST", "/api/disposition-bordereaux/"+bid+"/execute", map[string]any{})
	if mine := s.writerDo("GET", "/api/disposition-items/mine", nil); len(list(mine, "items")) == 0 {
		s.t.Fatalf("the case's manager sees the approval: %v", mine)
	}
	s.writerDo("POST", "/api/disposition-items/"+item+"/decide", map[string]any{"approve": true, "reason": "d'accord"})
	// Only an elimination is simulated (GLD-077).
	s.fails(codeFailedPrecondition, "POST", "/api/disposition-bordereaux/"+bid+"/simulate", map[string]any{})
	s.fails(codeNotFound, "POST", missing("/api/disposition-bordereaux")+"/simulate", map[string]any{})
	done := s.ok("POST", "/api/disposition-bordereaux/"+bid+"/execute", map[string]any{})
	if str(done, "bordereau", "status") != "BORDEREAU_STATUS_EXECUTED" || len(str(done, "bordereau", "proofSha256")) != 64 {
		s.t.Fatalf("execute: %v", done)
	}
	s.ok("GET", "/api/disposition-bordereaux/"+bid, nil)
	s.ok("GET", "/api/disposition-bordereaux?status=BORDEREAU_STATUS_EXECUTED", nil)
	s.fails(codeNotFound, "GET", missing("/api/disposition-bordereaux"), nil)
	s.fails(codeFailedPrecondition, "POST", "/api/disposition-bordereaux/"+bid+"/cancel", map[string]any{"reason": "trop tard"})
	s.fails(codeNotFound, "POST", missing("/api/disposition-items")+"/decide", map[string]any{"approve": true, "reason": "x"})
	// The package is still queued: nothing to rebuild yet (GLD-077).
	s.fails(codeFailedPrecondition, "POST", "/api/disposition-items/"+item+"/rebuild-transfer", map[string]any{})
	s.fails(codeNotFound, "POST", missing("/api/disposition-items")+"/rebuild-transfer", map[string]any{})
}

// portal covers the citizen view (GLD-086, GLD-101). The test servers
// authenticate employees only, so every citizen RPC and plain endpoint refuses
// them (the citizen's side is driven by internal/integration's TestPortalCitizenView
// and TestPortalFiling); the staff RPCs run once with their not-found mapping.
func (s *surface) portal() {
	for _, path := range []string{"/api/portal/me", "/api/portal/requests", "/api/portal/requests/" + s.caseID, "/api/portal/case-types", "/api/portal/notifications", "/api/portal/notification-preferences"} {
		s.fails(codePermissionDenied, "GET", path, nil)
	}
	s.fails(codePermissionDenied, "POST", "/api/portal/requests/"+s.caseID+"/answers", map[string]any{"requestEntryId": uuid.NewString(), "text": "x"})
	s.fails(codePermissionDenied, "POST", "/api/portal/requests", map[string]any{"caseTypeCode": "GENERIC_REQUEST", "title": "x", "text": "y"})
	s.fails(codePermissionDenied, "POST", "/api/portal/requests/"+s.caseID+"/withdraw", map[string]any{"reason": "x"})
	s.fails(codePermissionDenied, "POST", "/api/portal/notifications:read", map[string]any{"all": true})
	s.fails(codePermissionDenied, "PATCH", "/api/portal/notification-preferences", map[string]any{
		"preferences": []map[string]any{{"category": "NOTIFICATION_CATEGORY_SHARE", "email": false}},
	})
	if r := s.call(s.admin, adminToken, "GET", "/api/portal/documents/"+uuid.NewString()+"/content", nil); r.status != http.StatusForbidden {
		s.t.Fatalf("an employee downloads from the portal: HTTP %d", r.status)
	}
	if r := s.call(s.admin, adminToken, "POST", "/api/portal/uploads", nil); r.status != http.StatusForbidden {
		s.t.Fatalf("an employee uploads to the portal: HTTP %d", r.status)
	}
	if shares := s.ok("GET", "/api/cases/"+s.caseID+"/requester-shares", nil); shares["hasPortalRequester"] == true || len(list(shares, "shares")) != 0 {
		s.t.Fatalf("a case without a citizen requester shares nothing: %v", shares)
	}
	s.fails(codeNotFound, "GET", missing("/api/cases")+"/requester-shares", nil)
	s.fails(codeNotFound, "POST", missing("/api/cases")+"/requester-shares", map[string]any{"entryId": uuid.NewString()})
	s.fails(codeInvalidArgument, "POST", "/api/cases/"+s.caseID+"/requester-shares", map[string]any{})
	person := str(s.ok("POST", "/api/actors", map[string]any{
		"actorKind": "ACTOR_KIND_PERSON", "person": map[string]any{"lastName": "Portail", "firstName": s.token},
	}), "actor", "subjectRef", "id")
	externalID := strconv.FormatInt(800_000_000+rand.Int64N(100_000_000), 10)
	account := str(s.ok("POST", "/api/portal-accounts", map[string]any{"actorId": person, "externalId": externalID}), "account", "id")
	s.fails(codeAlreadyExists, "POST", "/api/portal-accounts", map[string]any{"actorId": person, "externalId": externalID})
	if accounts := list(s.ok("GET", "/api/actors/"+person+"/portal-accounts", nil), "accounts"); len(accounts) != 1 {
		s.t.Fatalf("the actor's portal account is listed: %v", accounts)
	}
	s.ok("POST", "/api/portal-accounts/"+account+"/disable", map[string]any{"reason": "test"})
	s.fails(codeNotFound, "POST", missing("/api/portal-accounts")+"/disable", map[string]any{"reason": "test"})
	s.expect(s.call(s.writer, writerToken, "GET", "/api/actors/"+person+"/portal-accounts", nil), codePermissionDenied, "accounts are for administrators")
}

// writerDo calls as the writer (reads and writes, no role) and requires a 2xx reply.
func (s *surface) writerDo(method, path string, body any) map[string]any {
	s.t.Helper()
	r := s.call(s.writer, writerToken, method, path, body)
	if r.status/100 != 2 {
		s.t.Fatalf("%s %s as writer: HTTP %d %v", method, path, r.status, r.body)
	}
	return r.body
}

// letterPlacements puts the case reference in the body of the felling note.
func letterPlacements() []map[string]any {
	return []map[string]any{{"fieldCode": "case.reference", "part": "word/document.xml", "paragraph": 2, "from": 6, "to": 12}}
}

// letters covers the letter templates (GLD-119): fields, preparation, versions,
// production and the two plain routes; without a converter, the PDF is refused.
func (s *surface) letters() {
	sc := &scenario{e2e: s.e2e}
	blob, _ := sc.uploadAs("lettre.docx", string(ooxmltest.FellingNoteWith(s.t, "z"+s.token)))
	if len(list(s.ok("GET", "/api/letter-fields", nil), "fields")) == 0 {
		s.t.Fatal("the field catalogue is empty")
	}
	outline := s.ok("POST", "/api/letter-outlines", map[string]any{"contentBlobId": blob})
	if len(list(outline, "outline", "parts")) < 2 {
		s.t.Fatalf("outline: %v", outline)
	}
	s.fails(codeInvalidArgument, "POST", "/api/letter-outlines", map[string]any{})
	preview := map[string]any{"contentBlobId": blob, "placements": letterPlacements(), "sample": "LETTER_PREVIEW_SAMPLE_LONG"}
	if docx, err := base64.StdEncoding.DecodeString(str(s.ok("POST", "/api/letter-previews", preview), "content")); err != nil || !strings.HasPrefix(string(docx), "PK") {
		s.t.Fatalf("preview: %v, %d bytes", err, len(docx))
	}
	preview["pdf"] = true
	s.fails(codeFailedPrecondition, "POST", "/api/letter-previews", preview)
	name := "Préavis surface " + s.token
	create := map[string]any{"name": name, "caseTypeCode": "GENERIC_REQUEST", "contentBlobId": blob, "placements": letterPlacements(), "reason": "test"}
	id := str(s.ok("POST", "/api/letter-templates", create), "template", "id")
	s.fails(codeAlreadyExists, "POST", "/api/letter-templates", create)
	path := "/api/letter-templates/" + id
	version := map[string]any{"expectedVersionNo": 1, "placements": letterPlacements(), "comment": "relue"}
	s.ok("POST", path+"/versions", version)
	if r := s.call(s.admin, adminToken, "POST", path+"/versions", version); r.status != http.StatusConflict {
		s.t.Fatalf("a version saved meanwhile: HTTP %d %v", r.status, r.body)
	}
	s.ok("PATCH", path, map[string]any{"description": "Lettre de préavis", "reason": "test"})
	if got := s.ok("GET", path, nil); len(list(got, "versions")) != 2 || str(got, "template", "description") != "Lettre de préavis" {
		s.t.Fatalf("template: %v", got)
	}
	s.fails(codeNotFound, "GET", missing("/api/letter-templates"), nil)
	if len(list(s.ok("GET", "/api/letter-templates?caseTypeCode=GENERIC_REQUEST", nil), "templates")) == 0 {
		s.t.Fatal("the template is listed")
	}
	caseID := str(s.ok("POST", "/api/cases", map[string]any{"caseTypeCode": "GENERIC_REQUEST", "title": "Lettre " + s.token}), "case", "subjectRef", "id")
	letter := s.ok("POST", "/api/cases/"+caseID+"/letters", map[string]any{"templateId": id})
	if str(letter, "document", "title") != name {
		s.t.Fatalf("letter: %v", letter)
	}
	s.fails(codeNotFound, "POST", "/api/cases/"+caseID+"/letters", map[string]any{"templateId": uuid.NewString()})

	for route, want := range map[string]int{
		path + "/versions/2/content":                                                 200,
		path + "/versions/1/content?source=true":                                     200,
		path + "/versions/9/content":                                                 404,
		path + "/versions/1/content?source=maybe":                                    400,
		"/api/documents/" + str(letter, "document", "subjectRef", "id") + "/pdf":     501,
		"/api/documents/" + str(letter, "document", "subjectRef", "id") + "/pdf?x=1": 400,
	} {
		if r := s.call(s.admin, adminToken, "GET", route, nil); r.status != want {
			s.t.Errorf("GET %s: HTTP %d, want %d", route, r.status, want)
		}
	}
	if r := s.call(s.writer, writerToken, "GET", path+"/versions/2/content", nil); r.status != http.StatusForbidden {
		s.t.Errorf("an employee without the role downloads a template: HTTP %d", r.status)
	}
}

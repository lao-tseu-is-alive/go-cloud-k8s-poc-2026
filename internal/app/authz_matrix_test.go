package app

import (
	"bytes"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	_ "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1" // registers the services
)

// rpcClass is what an RPC needs from its caller (GLD-107).
type rpcClass string

const (
	// classRead reads; what the caller may not read is filtered or refused.
	classRead rpcClass = "read"
	// classCreate creates a new subject, owned by its creator: any employee.
	classCreate rpcClass = "create"
	// classContribute needs CONTRIBUTE on the subject (or its case).
	classContribute rpcClass = "contribute"
	// classManage needs MANAGE on the subject (or its case).
	classManage rpcClass = "manage"
	// classFullControl needs FULL_CONTROL on the subject.
	classFullControl rpcClass = "full_control"
	// classAdmin needs the goeland:admin scope (ADMIN role).
	classAdmin rpcClass = "admin"
	// classRecords needs the goeland:records scope (RECORDS_MANAGER role).
	classRecords rpcClass = "records"
	// classTemplates needs the goeland:templates scope (TEMPLATE_MANAGER role).
	classTemplates rpcClass = "templates"
	// classOwn is reserved to the person concerned (assignee, recipient,
	// approver, the person a proposal is for) or to a level on the case.
	classOwn rpcClass = "own"
	// classAgent is reserved to an agent request (agentctx.WithOrigin).
	classAgent rpcClass = "agent"
	// classCitizen is reserved to a citizen's token (goeland:portal).
	classCitizen rpcClass = "citizen"
)

// refused is true for the classes an employee holding only READ on the
// subjects, without any role, must be refused.
func (c rpcClass) refused() bool {
	return c != classRead && c != classCreate
}

// authzFixtures are subjects an administrator created: the reader holds the
// baseline READ on them and nothing more.
type authzFixtures struct {
	admin, reader                               string // user ids
	caseID, docID, versionID, actorID, personID string
	thingID, groupID, unitID, relID, grantID    string
	entryID, validatedEntryID, taskID           string
	circulationID, recipientID, accountID       string
}

// body builds the request of an RPC from the fixtures.
type body func(f *authzFixtures) map[string]any

// rpcRule classifies an RPC and, when a reader must be refused, builds a
// request that reaches the authorization check.
type rpcRule struct {
	class   rpcClass
	request body
	// exempt explains why a refused RPC is not run by the matrix (no fixture
	// can be built over the API); its refusal is covered elsewhere.
	exempt string
}

func read() rpcRule   { return rpcRule{class: classRead} }
func create() rpcRule { return rpcRule{class: classCreate} }
func rule(c rpcClass, request body) rpcRule {
	return rpcRule{class: c, request: request}
}

// id builds a request holding one id field.
func id(field string, pick func(f *authzFixtures) string, extra ...any) body {
	return func(f *authzFixtures) map[string]any {
		m := map[string]any{field: pick(f), "reason": "matrice"}
		for i := 0; i+1 < len(extra); i += 2 {
			m[extra[i].(string)] = extra[i+1]
		}
		return m
	}
}

// bare builds a request holding one id field and nothing else.
func bare(field string, pick func(f *authzFixtures) string) body {
	return func(f *authzFixtures) map[string]any { return map[string]any{field: pick(f)} }
}

// randomID is a fresh id: an RPC refused on the caller's role answers before
// looking it up.
func randomID(*authzFixtures) string { return uuid.NewString() }

// catalogue is the request of a reference catalogue Create/Update.
func catalogue(extra ...any) body {
	return func(*authzFixtures) map[string]any {
		m := map[string]any{"code": "MATRIX_" + strings.ToUpper(uuid.NewString()[:8]), "label": "Matrice", "reason": "matrice"}
		for i := 0; i+1 < len(extra); i += 2 {
			m[extra[i].(string)] = extra[i+1]
		}
		return m
	}
}

var (
	caseOf    = func(f *authzFixtures) string { return f.caseID }
	docOf     = func(f *authzFixtures) string { return f.docID }
	actorOf   = func(f *authzFixtures) string { return f.actorID }
	thingOf   = func(f *authzFixtures) string { return f.thingID }
	groupOf   = func(f *authzFixtures) string { return f.groupID }
	unitOf    = func(f *authzFixtures) string { return f.unitID }
	relOf     = func(f *authzFixtures) string { return f.relID }
	entryOf   = func(f *authzFixtures) string { return f.entryID }
	taskOf    = func(f *authzFixtures) string { return f.taskID }
	circOf    = func(f *authzFixtures) string { return f.circulationID }
	accountOf = func(f *authzFixtures) string { return f.accountID }
)

// rpcMatrix classifies every RPC of the API (GLD-107). A new RPC fails
// TestRPCMatrixIsComplete until it is classified here; a refused one also
// needs a request, run by TestRPCMatrixRefusesReaders.
var rpcMatrix = map[string]rpcRule{
	// AccessService: grants need FULL_CONTROL; groups are administered by administrators (GLD-090).
	"goeland.v1.AccessService/GetMyAccess": read(),
	"goeland.v1.AccessService/ListGrants":  read(),
	"goeland.v1.AccessService/ListGroups":  read(),
	"goeland.v1.AccessService/GetGroup":    read(),
	"goeland.v1.AccessService/SetGrant": rule(classFullControl, func(f *authzFixtures) map[string]any {
		return map[string]any{"subjectId": f.caseID, "granteeKind": "GRANTEE_KIND_USER", "granteeId": f.reader, "level": "PERMISSION_MANAGE", "reason": "matrice"}
	}),
	"goeland.v1.AccessService/RevokeGrant": rule(classFullControl, id("grantId", func(f *authzFixtures) string { return f.grantID })),
	"goeland.v1.AccessService/CreateGroup": rule(classAdmin, func(*authzFixtures) map[string]any {
		return map[string]any{"name": "Matrice " + uuid.NewString()[:8]}
	}),
	"goeland.v1.AccessService/UpdateGroup":  rule(classAdmin, id("id", groupOf, "name", "Renommé")),
	"goeland.v1.AccessService/ArchiveGroup": rule(classAdmin, id("id", groupOf)),
	"goeland.v1.AccessService/AddGroupMember": rule(classAdmin, func(f *authzFixtures) map[string]any {
		return map[string]any{"groupId": f.groupID, "userId": f.reader}
	}),
	"goeland.v1.AccessService/RemoveGroupMember": rule(classAdmin, func(f *authzFixtures) map[string]any {
		return map[string]any{"groupId": f.groupID, "userId": f.admin, "reason": "matrice"}
	}),

	// ActorService.
	"goeland.v1.ActorService/GetActor":                   read(),
	"goeland.v1.ActorService/SearchActors":               read(),
	"goeland.v1.ActorService/ListOrganizationCategories": read(),
	"goeland.v1.ActorService/CreateActor":                create(),
	"goeland.v1.ActorService/UpdateActor":                rule(classManage, id("id", actorOf, "displayName", "Renommé")),
	"goeland.v1.ActorService/DeleteActor":                rule(classFullControl, id("id", actorOf)),
	"goeland.v1.ActorService/CreateOrganizationCategory": rule(classAdmin, catalogue()),
	"goeland.v1.ActorService/UpdateOrganizationCategory": rule(classAdmin, catalogue()),

	// CaseExportService: an export needs MANAGE on the case.
	"goeland.v1.CaseExportService/GetCaseExport":     read(),
	"goeland.v1.CaseExportService/ListCaseExports":   read(),
	"goeland.v1.CaseExportService/RequestCaseExport": rule(classManage, id("caseId", caseOf)),

	// NotificationService (GLD-102): one's own notifications, preferences and
	// subscriptions, a personal state any employee holds (read); the failed
	// mails are the administrators'.
	"goeland.v1.NotificationService/ListMyNotifications":             read(),
	"goeland.v1.NotificationService/MarkNotificationsRead":           read(),
	"goeland.v1.NotificationService/GetMyNotificationPreferences":    read(),
	"goeland.v1.NotificationService/UpdateMyNotificationPreferences": read(),
	"goeland.v1.NotificationService/ListFailedNotifications":         rule(classAdmin, func(*authzFixtures) map[string]any { return map[string]any{} }),
	// Subscriptions (GLD-111): each for oneself, a case subscription needs READ
	// on the case (checked by the service, NOT_FOUND otherwise).
	"goeland.v1.NotificationService/ListMyNotificationSubscriptions":  read(),
	"goeland.v1.NotificationService/SetMyNotificationSubscription":    read(),
	"goeland.v1.NotificationService/DeleteMyNotificationSubscription": read(),
	"goeland.v1.NotificationService/UpdateMyNotificationDigest":       read(),

	// CaseService.
	"goeland.v1.CaseService/GetCase":       read(),
	"goeland.v1.CaseService/SearchCases":   read(),
	"goeland.v1.CaseService/ListCaseTypes": read(),
	"goeland.v1.CaseService/CreateCase":    create(),
	"goeland.v1.CaseService/UpdateCase":    rule(classManage, id("id", caseOf, "title", "Réécrit")),
	"goeland.v1.CaseService/TransitionCase": rule(classManage, id("id", caseOf,
		"targetStatus", "CASE_STATUS_IN_PROGRESS")),
	"goeland.v1.CaseService/DeleteCase":     rule(classFullControl, id("id", caseOf)),
	"goeland.v1.CaseService/CreateCaseType": rule(classAdmin, catalogue("businessRefNamespace", "MTX")),
	"goeland.v1.CaseService/UpdateCaseType": rule(classAdmin, catalogue()),
	"goeland.v1.CaseService/SetCaseTypeDefaultGrants": rule(classAdmin, func(*authzFixtures) map[string]any {
		return map[string]any{"code": "GENERIC_REQUEST", "reason": "matrice"}
	}),

	// CirculationService.
	"goeland.v1.CirculationService/GetCirculation":       read(),
	"goeland.v1.CirculationService/ListCaseCirculations": read(),
	"goeland.v1.CirculationService/CreateCirculation": rule(classManage, func(f *authzFixtures) map[string]any {
		return map[string]any{"caseId": f.caseID, "title": "Matrice", "recipients": []map[string]any{{"assigneeUserId": f.reader}}}
	}),
	"goeland.v1.CirculationService/RespondToCirculation": rule(classOwn, func(f *authzFixtures) map[string]any {
		return map[string]any{"recipientId": f.recipientID, "response": "CIRCULATION_RESPONSE_FAVORABLE", "text": "Sans remarque"}
	}),
	"goeland.v1.CirculationService/CancelCirculation": rule(classManage, id("id", circOf)),

	// CoreService.
	"goeland.v1.CoreService/GetSubjectRef":          read(),
	"goeland.v1.CoreService/LookupSubjects":         read(),
	"goeland.v1.CoreService/SearchSubjects":         read(),
	"goeland.v1.CoreService/ListRelationships":      read(),
	"goeland.v1.CoreService/SummarizeRelationships": read(),
	"goeland.v1.CoreService/ListRelationshipTypes":  read(),
	"goeland.v1.CoreService/ListAuditEvents":        read(),
	"goeland.v1.CoreService/ListAccessAuditEvents":  read(),
	"goeland.v1.CoreService/ListReferenceChanges":   read(),
	"goeland.v1.CoreService/GetCurrentUser":         read(),
	"goeland.v1.CoreService/BatchGetUsers":          read(),
	"goeland.v1.CoreService/SearchUsers":            read(),
	"goeland.v1.CoreService/ListAppRoles":           read(),
	"goeland.v1.CoreService/ListUserRoles":          read(),
	"goeland.v1.CoreService/ListRoleHolders":        read(),
	"goeland.v1.CoreService/CreateSubjectRef":       create(),
	"goeland.v1.CoreService/AssignBusinessRef": rule(classManage, func(f *authzFixtures) map[string]any {
		return map[string]any{"subjectId": f.thingID, "businessRef": map[string]any{"namespace": "MTX", "allocate": true}, "reason": "matrice"}
	}),
	"goeland.v1.CoreService/LinkSubjects": rule(classManage, func(f *authzFixtures) map[string]any {
		return map[string]any{"sourceSubjectId": f.caseID, "targetSubjectId": f.thingID, "relationshipTypeCode": "CASE_CONCERNS_THING"}
	}),
	"goeland.v1.CoreService/UnlinkSubjects":  rule(classManage, id("relationshipId", relOf)),
	"goeland.v1.CoreService/EndRelationship": rule(classManage, id("relationshipId", relOf)),
	"goeland.v1.CoreService/RegisterUser": rule(classAdmin, func(*authzFixtures) map[string]any {
		return map[string]any{"userId": strconv.Itoa(700_000 + rand.IntN(99_999)), "displayName": "Matrice", "reason": "matrice"}
	}),
	"goeland.v1.CoreService/GrantUserRole": rule(classAdmin, func(f *authzFixtures) map[string]any {
		return map[string]any{"userId": f.reader, "roleCode": "ADMIN", "reason": "matrice"}
	}),
	"goeland.v1.CoreService/RevokeUserRole": rule(classAdmin, func(f *authzFixtures) map[string]any {
		return map[string]any{"userId": f.admin, "roleCode": "ADMIN", "reason": "matrice"}
	}),
	"goeland.v1.CoreService/CreateRelationshipType": rule(classAdmin, catalogue("sourceKind", "SUBJECT_KIND_CASE", "targetKind", "SUBJECT_KIND_THING")),
	"goeland.v1.CoreService/UpdateRelationshipType": rule(classAdmin, catalogue()),
	"goeland.v1.CoreService/GetOutboxStatus":        rule(classAdmin, func(*authzFixtures) map[string]any { return map[string]any{} }),
	"goeland.v1.CoreService/ReplayOutboxEvents": rule(classAdmin, func(*authzFixtures) map[string]any {
		return map[string]any{"allFailed": true}
	}),

	// DocumentService.
	"goeland.v1.DocumentService/GetDocument":             read(),
	"goeland.v1.DocumentService/SearchDocuments":         read(),
	"goeland.v1.DocumentService/ListDocumentTypes":       read(),
	"goeland.v1.DocumentService/ListDocumentVersions":    read(),
	"goeland.v1.DocumentService/VerifyDocumentIntegrity": read(),
	"goeland.v1.DocumentService/CreateDocument":          create(),
	// Any reader may reverify a version's bytes; the outcome is audited (GLD-021).
	"goeland.v1.DocumentService/VerifyDocumentContent": read(),
	"goeland.v1.DocumentService/AddDocumentVersion": rule(classManage, func(f *authzFixtures) map[string]any {
		return map[string]any{"documentId": f.docID, "reason": "matrice"}
	}),
	"goeland.v1.DocumentService/UpdateDocumentMetadata": rule(classManage, id("id", docOf, "title", "Réécrit")),
	"goeland.v1.DocumentService/FinalizeDocument":       rule(classManage, id("id", docOf)),
	"goeland.v1.DocumentService/LinkDocument": rule(classManage, func(f *authzFixtures) map[string]any {
		return map[string]any{"documentId": f.docID, "targetSubjectId": f.thingID, "relationshipTypeCode": "DOCUMENT_REPRESENTS_THING"}
	}),
	"goeland.v1.DocumentService/DeleteDocument":     rule(classFullControl, id("id", docOf)),
	"goeland.v1.DocumentService/CreateDocumentType": rule(classAdmin, catalogue()),
	"goeland.v1.DocumentService/UpdateDocumentType": rule(classAdmin, catalogue()),

	// OrgUnitService: administrators only (GLD-090).
	"goeland.v1.OrgUnitService/GetOrgUnit":       read(),
	"goeland.v1.OrgUnitService/ListOrgUnits":     read(),
	"goeland.v1.OrgUnitService/SearchOrgUnits":   read(),
	"goeland.v1.OrgUnitService/ListOrgUnitTypes": read(),
	"goeland.v1.OrgUnitService/CreateOrgUnit": rule(classAdmin, func(*authzFixtures) map[string]any {
		return map[string]any{"orgUnitTypeCode": "SERVICE", "label": "Matrice " + uuid.NewString()[:8]}
	}),
	"goeland.v1.OrgUnitService/UpdateOrgUnit": rule(classAdmin, id("id", unitOf,
		"orgUnitTypeCode", "SERVICE", "label", "Renommé")),
	"goeland.v1.OrgUnitService/DissolveOrgUnit":   rule(classAdmin, id("id", unitOf)),
	"goeland.v1.OrgUnitService/CreateOrgUnitType": rule(classAdmin, catalogue()),
	"goeland.v1.OrgUnitService/UpdateOrgUnitType": rule(classAdmin, catalogue()),

	// PortalService: a citizen's token only (GLD-086).
	"goeland.v1.PortalService/GetPortalProfile":    rule(classCitizen, func(*authzFixtures) map[string]any { return map[string]any{} }),
	"goeland.v1.PortalService/ListMyRequests":      rule(classCitizen, func(*authzFixtures) map[string]any { return map[string]any{} }),
	"goeland.v1.PortalService/ListPortalCaseTypes": rule(classCitizen, func(*authzFixtures) map[string]any { return map[string]any{} }),
	"goeland.v1.PortalService/GetMyRequest":        rule(classCitizen, bare("caseId", caseOf)),
	"goeland.v1.PortalService/AnswerMyRequest": rule(classCitizen, func(f *authzFixtures) map[string]any {
		return map[string]any{"caseId": f.caseID, "requestEntryId": f.validatedEntryID, "text": "Réponse"}
	}),
	"goeland.v1.PortalService/FileRequest": rule(classCitizen, func(*authzFixtures) map[string]any {
		return map[string]any{"caseTypeCode": "GENERIC_REQUEST", "title": "Demande", "text": "Texte"}
	}),
	"goeland.v1.PortalService/WithdrawMyRequest":         rule(classCitizen, id("caseId", caseOf)),
	"goeland.v1.PortalService/ListMyPortalNotifications": rule(classCitizen, func(*authzFixtures) map[string]any { return map[string]any{} }),
	"goeland.v1.PortalService/MarkMyPortalNotificationsRead": rule(classCitizen, func(*authzFixtures) map[string]any {
		return map[string]any{"all": true}
	}),
	"goeland.v1.PortalService/GetMyPortalNotificationPreferences": rule(classCitizen, func(*authzFixtures) map[string]any { return map[string]any{} }),
	"goeland.v1.PortalService/UpdateMyPortalNotificationPreferences": rule(classCitizen, func(*authzFixtures) map[string]any {
		return map[string]any{"preferences": []map[string]any{{"category": "NOTIFICATION_CATEGORY_SHARE", "email": false}}}
	}),

	// PortalStaffService: shares need CONTRIBUTE, accounts administrators.
	"goeland.v1.PortalStaffService/ListRequesterShares": read(),
	"goeland.v1.PortalStaffService/ListPortalAccounts":  rule(classAdmin, func(f *authzFixtures) map[string]any { return map[string]any{"actorId": f.personID} }),
	"goeland.v1.PortalStaffService/ShareWithRequester": rule(classContribute, func(f *authzFixtures) map[string]any {
		return map[string]any{"caseId": f.caseID, "entryId": f.validatedEntryID}
	}),
	"goeland.v1.PortalStaffService/CreatePortalAccount": rule(classAdmin, func(f *authzFixtures) map[string]any {
		return map[string]any{"actorId": f.personID, "externalId": "9" + uuid.NewString()[:7]}
	}),
	"goeland.v1.PortalStaffService/DisablePortalAccount": rule(classAdmin, id("id", accountOf)),

	// ProposalService: an agent proposes (GLD-030), the person concerned decides.
	"goeland.v1.ProposalService/GetProposal":       read(),
	"goeland.v1.ProposalService/ListCaseProposals": read(),
	"goeland.v1.ProposalService/ListMyProposals":   read(),
	"goeland.v1.ProposalService/ProposeTask": rule(classAgent, func(f *authzFixtures) map[string]any {
		return map[string]any{"caseId": f.caseID, "task": map[string]any{"taskTypeCode": "OTHER", "title": "Proposée"}, "rationale": "matrice"}
	}),
	"goeland.v1.ProposalService/ProposeRelationship": rule(classAgent, func(f *authzFixtures) map[string]any {
		return map[string]any{"caseId": f.caseID, "relationship": map[string]any{"relationshipTypeCode": "CASE_CONCERNS_THING", "sourceSubjectId": f.caseID, "targetSubjectId": f.thingID}, "rationale": "matrice"}
	}),
	"goeland.v1.ProposalService/ProposeCirculationAnswer": rule(classAgent, func(f *authzFixtures) map[string]any {
		return map[string]any{"recipientId": f.recipientID, "response": "CIRCULATION_RESPONSE_FAVORABLE", "text": "Proposé", "rationale": "matrice"}
	}),
	"goeland.v1.ProposalService/AcceptProposal": {class: classOwn,
		exempt: "a proposal is made by an agent only; internal/integration TestAIProposals refuses an agent accepting one"},
	"goeland.v1.ProposalService/RejectProposal": {class: classOwn,
		exempt: "a proposal is made by an agent only; internal/integration TestAIProposals refuses rejecting another's proposal without MANAGE"},

	// LetterTemplateService: templates by template managers, letters with CONTRIBUTE on the case (GLD-119).
	"goeland.v1.LetterTemplateService/ListLetterFields":    read(),
	"goeland.v1.LetterTemplateService/ListLetterTemplates": read(),
	"goeland.v1.LetterTemplateService/GetLetterTemplate":   read(),
	"goeland.v1.LetterTemplateService/OutlineLetter":       rule(classTemplates, bare("templateId", randomID)),
	"goeland.v1.LetterTemplateService/PreviewLetter": rule(classTemplates, func(*authzFixtures) map[string]any {
		return map[string]any{"templateId": uuid.NewString(), "placements": letterPlacements()}
	}),
	"goeland.v1.LetterTemplateService/CreateLetterTemplate": rule(classTemplates, func(*authzFixtures) map[string]any {
		return map[string]any{"name": "Matrice", "caseTypeCode": "GENERIC_REQUEST", "contentBlobId": uuid.NewString(), "placements": letterPlacements(), "reason": "matrice"}
	}),
	"goeland.v1.LetterTemplateService/AddLetterTemplateVersion": rule(classTemplates, func(*authzFixtures) map[string]any {
		return map[string]any{"id": uuid.NewString(), "expectedVersionNo": 1, "placements": letterPlacements(), "comment": "matrice"}
	}),
	"goeland.v1.LetterTemplateService/UpdateLetterTemplate": rule(classTemplates, id("id", randomID, "name", "Matrice")),
	"goeland.v1.LetterTemplateService/GenerateLetter": rule(classContribute, func(f *authzFixtures) map[string]any {
		return map[string]any{"caseId": f.caseID, "templateId": uuid.NewString()}
	}),

	// RetentionService: policies by administrators, the rest by records managers (GLD-032).
	"goeland.v1.RetentionService/ListRetentionPolicies":      read(),
	"goeland.v1.RetentionService/GetCaseRetention":           read(),
	"goeland.v1.RetentionService/ListMyDispositionApprovals": read(),
	"goeland.v1.RetentionService/CreateRetentionPolicy": rule(classAdmin, catalogue("durationYears", 3,
		"finalDisposition", "FINAL_DISPOSITION_REVIEW")),
	"goeland.v1.RetentionService/UpdateRetentionPolicy": rule(classAdmin, catalogue("durationYears", 3,
		"finalDisposition", "FINAL_DISPOSITION_REVIEW")),
	"goeland.v1.RetentionService/ApplyCaseTypeRetention": rule(classAdmin, func(*authzFixtures) map[string]any {
		return map[string]any{"caseTypeCode": "GENERIC_REQUEST", "reason": "matrice"}
	}),
	"goeland.v1.RetentionService/PlaceRetentionHold":   rule(classRecords, id("caseId", caseOf)),
	"goeland.v1.RetentionService/ReleaseRetentionHold": rule(classRecords, id("caseId", caseOf)),
	"goeland.v1.RetentionService/ListDueRetentions":    rule(classRecords, func(*authzFixtures) map[string]any { return map[string]any{} }),
	"goeland.v1.RetentionService/ListDispositionBordereaux": rule(classRecords, func(*authzFixtures) map[string]any {
		return map[string]any{}
	}),
	"goeland.v1.RetentionService/GetDispositionBordereau": rule(classRecords, bare("id", randomID)),
	"goeland.v1.RetentionService/CreateDispositionBordereau": rule(classRecords, func(f *authzFixtures) map[string]any {
		return map[string]any{"finalDisposition": "FINAL_DISPOSITION_DESTROY", "reason": "matrice", "caseIds": []string{f.caseID}}
	}),
	"goeland.v1.RetentionService/ExecuteDispositionBordereau": rule(classRecords, bare("id", randomID)),
	"goeland.v1.RetentionService/RebuildTransferPackage":      rule(classRecords, bare("id", randomID)),
	"goeland.v1.RetentionService/SimulateElimination":         rule(classRecords, bare("id", randomID)),
	"goeland.v1.RetentionService/CancelDispositionBordereau":  rule(classRecords, id("id", randomID)),
	"goeland.v1.RetentionService/DecideDispositionItem": {class: classOwn,
		exempt: "an item exists only for a case whose retention fell due; internal/integration TestDispositionBordereauArchive refuses the preparer"},

	// TaskService: MANAGE on the case; start and complete by the assignee or CONTRIBUTE.
	"goeland.v1.TaskService/GetTask":       read(),
	"goeland.v1.TaskService/ListCaseTasks": read(),
	"goeland.v1.TaskService/ListMyTasks":   read(),
	"goeland.v1.TaskService/ListTaskTypes": read(),
	"goeland.v1.TaskService/CreateTask": rule(classManage, func(f *authzFixtures) map[string]any {
		return map[string]any{"caseId": f.caseID, "taskTypeCode": "OTHER", "title": "Matrice"}
	}),
	"goeland.v1.TaskService/UpdateTask": rule(classManage, id("id", taskOf, "taskTypeCode", "OTHER", "title", "Réécrite")),
	"goeland.v1.TaskService/AssignTask": rule(classManage, func(f *authzFixtures) map[string]any {
		return map[string]any{"id": f.taskID, "assigneeUserId": f.reader, "reason": "matrice"}
	}),
	"goeland.v1.TaskService/StartTask":      rule(classOwn, func(f *authzFixtures) map[string]any { return map[string]any{"id": f.taskID} }),
	"goeland.v1.TaskService/CompleteTask":   rule(classOwn, func(f *authzFixtures) map[string]any { return map[string]any{"id": f.taskID} }),
	"goeland.v1.TaskService/CancelTask":     rule(classManage, id("id", taskOf)),
	"goeland.v1.TaskService/ReopenTask":     rule(classManage, id("id", taskOf)),
	"goeland.v1.TaskService/CreateTaskType": rule(classAdmin, catalogue()),
	"goeland.v1.TaskService/UpdateTaskType": rule(classAdmin, catalogue()),

	// ThingService.
	"goeland.v1.ThingService/GetThing":        read(),
	"goeland.v1.ThingService/SearchThings":    read(),
	"goeland.v1.ThingService/ListThingTypes":  read(),
	"goeland.v1.ThingService/CreateThing":     create(),
	"goeland.v1.ThingService/UpdateThing":     rule(classManage, id("id", thingOf, "name", "Renommé")),
	"goeland.v1.ThingService/DeleteThing":     rule(classFullControl, id("id", thingOf)),
	"goeland.v1.ThingService/CreateThingType": rule(classAdmin, catalogue()),
	"goeland.v1.ThingService/UpdateThingType": rule(classAdmin, catalogue()),

	// TimelineService: CONTRIBUTE on the case (or the author), lock and withdraw MANAGE.
	"goeland.v1.TimelineService/GetTimelineEntry":    read(),
	"goeland.v1.TimelineService/ListTimelineEntries": read(),
	"goeland.v1.TimelineService/CreateTimelineEntry": rule(classContribute, func(f *authzFixtures) map[string]any {
		return map[string]any{"caseId": f.caseID, "entryType": "TIMELINE_ENTRY_TYPE_COMMENT", "body": "Matrice"}
	}),
	"goeland.v1.TimelineService/UpdateTimelineEntry": rule(classContribute, id("id", entryOf,
		"entryType", "TIMELINE_ENTRY_TYPE_COMMENT", "body", "Réécrit")),
	"goeland.v1.TimelineService/ValidateTimelineEntry": rule(classContribute, id("id", entryOf)),
	"goeland.v1.TimelineService/LockTimelineEntry": rule(classManage, id("id", func(f *authzFixtures) string {
		return f.validatedEntryID
	})),
	"goeland.v1.TimelineService/WithdrawTimelineEntry": rule(classManage, id("id", func(f *authzFixtures) string {
		return f.validatedEntryID
	})),
	"goeland.v1.TimelineService/LinkTimelineDocument": rule(classContribute, func(f *authzFixtures) map[string]any {
		return map[string]any{"entryId": f.entryID, "documentId": f.docID}
	}),
	"goeland.v1.TimelineService/UnlinkTimelineDocument": rule(classContribute, func(f *authzFixtures) map[string]any {
		return map[string]any{"entryId": f.entryID, "documentId": f.docID, "reason": "matrice"}
	}),
}

// apiProcedures lists every RPC of the goeland.v1 services, as
// "goeland.v1.Service/Method".
func apiProcedures() []string {
	var out []string
	protoregistry.GlobalFiles.RangeFilesByPackage("goeland.v1", func(fd protoreflect.FileDescriptor) bool {
		for i := range fd.Services().Len() {
			svc := fd.Services().Get(i)
			for j := range svc.Methods().Len() {
				out = append(out, string(svc.FullName())+"/"+string(svc.Methods().Get(j).Name()))
			}
		}
		return true
	})
	sort.Strings(out)
	return out
}

// TestRPCMatrixIsComplete fails when an RPC is not classified, when the
// matrix names an RPC that no longer exists, or when a refused RPC has
// neither a request nor a documented exemption (GLD-107).
func TestRPCMatrixIsComplete(t *testing.T) {
	procedures := apiProcedures()
	if len(procedures) < 100 {
		t.Fatalf("the goeland.v1 services are not registered: %d RPCs", len(procedures))
	}
	for _, p := range procedures {
		r, ok := rpcMatrix[p]
		switch {
		case !ok:
			t.Errorf("%s is not classified in rpcMatrix: say what it needs from its caller", p)
		case r.class.refused() && r.request == nil && r.exempt == "":
			t.Errorf("%s (%s) needs a request for TestRPCMatrixRefusesReaders, or an exemption with its reason", p, r.class)
		case !r.class.refused() && (r.request != nil || r.exempt != ""):
			t.Errorf("%s (%s) is not refused to a reader: it takes no request", p, r.class)
		}
	}
	for p := range rpcMatrix {
		if !slices.Contains(procedures, p) {
			t.Errorf("rpcMatrix names %s, which is not an RPC", p)
		}
	}
}

// TestRPCMatrixRefusesReaders runs every refused RPC, over the Connect
// protocol against the real handler, as an employee holding only the
// baseline READ on the subjects an administrator created, without any role,
// and requires PERMISSION_DENIED (GLD-107). Same database requirement as
// TestScenarioV2.
func TestRPCMatrixRefusesReaders(t *testing.T) {
	e := newE2E(t)
	f := newAuthzFixtures(e)
	procedures := make([]string, 0, len(rpcMatrix))
	for p, r := range rpcMatrix {
		if r.class.refused() && r.request != nil {
			procedures = append(procedures, p)
		}
	}
	sort.Strings(procedures)
	t.Logf("%d RPCs run as a reader", len(procedures))
	for _, p := range procedures {
		r := rpcMatrix[p]
		status, code := e.connect(e.writer, writerToken, p, r.request(f))
		if code != "permission_denied" {
			t.Errorf("%s (%s) as a reader: want permission_denied, got HTTP %d %q", p, r.class, status, code)
		}
	}
}

// connect sends a unary Connect JSON request and returns the HTTP status and
// the Connect error code ("" on success).
func (e *e2e) connect(srv *httptest.Server, token, procedure string, body map[string]any) (int, string) {
	e.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		e.t.Fatalf("encode %s: %v", procedure, err)
	}
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/"+procedure, bytes.NewReader(raw))
	if err != nil {
		e.t.Fatalf("request %s: %v", procedure, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("%s: %v", procedure, err)
	}
	defer func() { _ = resp.Body.Close() }()
	reply, _ := io.ReadAll(resp.Body)
	var failure struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(reply, &failure)
	return resp.StatusCode, failure.Code
}

// newAuthzFixtures creates, as the administrator, one subject of each kind
// and the case-owned entities the refused RPCs address.
func newAuthzFixtures(e *e2e) *authzFixtures {
	s := &scenario{e2e: e, token: strings.ReplaceAll(uuid.NewString(), "-", "")[:10]}
	f := &authzFixtures{admin: e.operators[0], reader: e.operators[1]}
	e.call(e.writer, writerToken, "GET", "/api/me", nil) // the reader exists as a user
	f.caseID = str(e.ok("POST", "/api/cases", map[string]any{"caseTypeCode": "GENERIC_REQUEST", "title": "Matrice " + s.token}), "case", "subjectRef", "id")
	blob, _ := s.upload("%PDF matrice " + s.token)
	doc := e.ok("POST", "/api/documents", map[string]any{"documentTypeCode": "PLAN", "title": "Plan matrice", "contentBlobId": blob, "linkToCaseId": f.caseID})
	f.docID, f.versionID = str(doc, "document", "subjectRef", "id"), str(doc, "document", "currentVersion", "id")
	f.actorID = str(e.ok("POST", "/api/actors", map[string]any{
		"actorKind": "ACTOR_KIND_ORGANIZATION", "displayName": "Bureau matrice " + s.token, "organization": map[string]any{"legalName": "Bureau matrice SA"},
	}), "actor", "subjectRef", "id")
	f.personID = str(e.ok("POST", "/api/actors", map[string]any{
		"actorKind": "ACTOR_KIND_PERSON", "person": map[string]any{"lastName": "Matrice " + s.token},
	}), "actor", "subjectRef", "id")
	e0, n0 := 2_538_000+float64(rand.IntN(1000))*10, 1_152_000+float64(rand.IntN(1000))*10
	f.thingID = str(e.ok("POST", "/api/things", map[string]any{
		"thingTypeCode": "BUILDING", "name": "Bâtiment matrice", "geometryGeojson": square(e0, n0, 20),
		"building": map[string]any{"egid": 100_000_000 + rand.IntN(800_000_000)},
	}), "thing", "subjectRef", "id")
	f.groupID = str(e.ok("POST", "/api/groups", map[string]any{"name": "Matrice " + s.token}), "group", "subjectRef", "id")
	e.ok("POST", "/api/groups/"+f.groupID+"/members", map[string]any{"userId": f.admin})
	f.unitID = str(e.ok("POST", "/api/org-units", map[string]any{"orgUnitTypeCode": "SERVICE", "label": "Matrice " + s.token}), "orgUnit", "subjectRef", "id")
	f.relID = str(e.ok("POST", "/api/relationships", map[string]any{"sourceSubjectId": f.caseID, "targetSubjectId": f.actorID, "relationshipTypeCode": "CASE_HAS_ACTOR_REQUESTER"}), "relationship", "id")
	f.grantID = str(e.ok("POST", "/api/subjects/"+f.caseID+"/grants", map[string]any{
		"granteeKind": "GRANTEE_KIND_ORG_UNIT", "granteeId": f.unitID, "level": "PERMISSION_READ", "reason": "matrice",
	}), "grant", "id")
	f.entryID = str(e.ok("POST", "/api/cases/"+f.caseID+"/timeline", map[string]any{
		"entryType": "TIMELINE_ENTRY_TYPE_COMMENT", "body": "Brouillon", "visibility": "TIMELINE_VISIBILITY_CASE_PARTICIPANTS",
	}), "entry", "id")
	e.ok("POST", "/api/timeline-entries/"+f.entryID+"/documents", map[string]any{"documentId": f.docID})
	f.validatedEntryID = str(e.ok("POST", "/api/cases/"+f.caseID+"/timeline", map[string]any{
		"entryType": "TIMELINE_ENTRY_TYPE_COMMENT", "body": "Validée", "visibility": "TIMELINE_VISIBILITY_CASE_PARTICIPANTS",
	}), "entry", "id")
	e.ok("POST", "/api/timeline-entries/"+f.validatedEntryID+"/validate", map[string]any{})
	f.taskID = str(e.ok("POST", "/api/cases/"+f.caseID+"/tasks", map[string]any{"taskTypeCode": "OTHER", "title": "Tâche matrice", "assigneeUserId": f.admin}), "task", "id")
	c := e.ok("POST", "/api/cases/"+f.caseID+"/circulations", map[string]any{"title": "Circulation matrice", "recipients": []map[string]any{{"assigneeUserId": f.admin}}})
	f.circulationID = str(c, "circulation", "id")
	f.recipientID = str(list(c, "circulation", "recipients")[0], "id")
	f.accountID = str(e.ok("POST", "/api/portal-accounts", map[string]any{"actorId": f.personID, "externalId": "8" + s.token[:7]}), "account", "id")
	for name, v := range map[string]string{"case": f.caseID, "document": f.docID, "version": f.versionID, "relationship": f.relID, "grant": f.grantID, "recipient": f.recipientID, "account": f.accountID} {
		if v == "" {
			e.t.Fatalf("fixture %s was not created", name)
		}
	}
	for _, subject := range []string{f.caseID, f.docID, f.actorID, f.thingID, f.groupID, f.unitID} {
		access := e.call(e.writer, writerToken, "GET", "/api/subjects/"+subject+"/access", nil)
		if lvl := str(access.body, "access", "level"); lvl != "PERMISSION_READ" {
			e.t.Fatalf("the reader holds exactly READ on the fixtures, got %q on %s", lvl, subject)
		}
	}
	return f
}

// Package portal implements the citizen view of the Goéland POC, the
// e-guichet (roadmap GLD-086): a citizen sees its requests and what an
// employee shared with it, answers a request for more information, files a
// new request and withdraws it while untouched (filing.go, GLD-101).
//
// A citizen is an ACTOR with a portal account (portal_account), a world apart
// from the employees: its tokens carry rights.ScopePortal alone (enforced by
// core.RecordingVerifier), it is never an application user and no employee
// role, grant, unit or group applies to it. Its operator id in the audit and
// the access log is "portal:<actor id>" (Citizen.OperatorID).
//
// PortalService builds the citizen's own read view, never an employee RPC
// with a filter: its requests are the cases where its actor holds an open
// CASE_HAS_ACTOR_REQUESTER edge; it sees their reference, title, type, status
// and status steps (without their internal reason), and only what was shared
// with it explicitly in requester_share: a validated or locked timeline entry
// visible to the participants, or one document version. Every request detail
// read and every download is recorded in the access log (source REQUESTER).
// Its answer to a shared REQUEST entry deposits its attachments on the case
// (document.DepositTx, type INCOMING_LETTER, authored by its actor), records a
// locked RESPONSE entry (timeline.RecordRequesterAnswerTx) and shares both
// back with it, in one transaction, on a case that is not closed.
//
// PortalStaffService is the employees' side: sharing with the requester
// (CONTRIBUTE on the case, READ on a document; audited SHARED_WITH_REQUESTER on
// the case; never withdrawn) and the citizens' accounts (goeland:admin;
// PORTAL_ACCOUNT_CREATED / _DISABLED audited on the actor).
//
// Import order: portal → casefile (and below it document, notification, task,
// timeline) → core; no domain imports this package.
package portal

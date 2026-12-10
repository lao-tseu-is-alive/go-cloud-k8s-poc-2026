// Package notification implements the Goéland POC notifications (roadmap
// GLD-102): the first business consumer of the outbox (GLD-028).
//
// It works in two stages. Consumer, registered in the outbox worker, turns
// some business events into one notification row per recipient: a task given
// to a person (TASK_MINE) or to a unit (TASK_UNIT: its dispatchers, set with
// USER_DISPATCHES_ORG_UNIT, or the members of a unit of at most SmallUnit
// members without one), a citizen's answer (CITIZEN_ANSWER: the assignees of
// the case's open tasks, else its owner), and, for a citizen, an element
// shared with it (SHARE) or the acknowledgement of its filing (FILED). The row
// is unique per (audit event, recipient), so a redelivered event adds nothing;
// an event older than MaxAge, the operator of the change (a citizen's
// acknowledgement of its own filing aside) and an employee who may not read
// the case are never notified. The row records whether it must be
// mailed (the person's preference for its category, and an SMTP relay).
//
// Sender, run in the background by every replica, claims the rows to mail
// (FOR UPDATE SKIP LOCKED with a lease), renders the message in the server's
// language — the kind of notice, the case's reference and title and its stable
// link, never more of the case — sends it through a Mailer, and records the
// outcome; a failure is retried with a growing delay, then given up and shown
// to administrators. Rows older than Retention are purged.
//
// Service reads one's notifications, read marks and preferences, for an
// employee (NotificationService) or a citizen (through PortalService), and the
// failed e-mails for administrators. The package reads the case, task,
// timeline, portal and membership tables directly and imports no domain
// package; only the portal imports it, for the citizen's side.
package notification

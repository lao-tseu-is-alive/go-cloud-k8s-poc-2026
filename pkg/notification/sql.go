package notification

import "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/core"

// readableCase is "the viewer may read the notification's case" (GLD-049).
var readableCase = core.ReadableSQL("n.case_id", "")

// --- consumer: the event and its recipients ---------------------------------------

// auditEventSQL reads the operator and the metadata of the audited change.
const auditEventSQL = `SELECT actor_user_id, metadata FROM audit_event WHERE id = @id`

// openTaskAssigneeSQL reads the assignee of a task still open or in progress.
const openTaskAssigneeSQL = `
SELECT assignee_user_id, assignee_org_unit_id FROM case_task
WHERE id = @id AND case_id = @case_id AND status IN (1, 2)`

// unitUsersSQL lists the users holding an open relationship of type @type_code
// to the unit (its dispatchers or its members).
const unitUsersSQL = `
SELECT DISTINCT u.user_id
FROM subject_relationship r
JOIN relationship_type rt ON rt.id = r.relationship_type_id AND rt.code = @type_code
JOIN app_user u ON u.subject_id = r.source_subject_id
WHERE r.target_subject_id = @unit_id AND r.deleted_at IS NULL AND r.valid_to IS NULL
ORDER BY u.user_id`

// requesterCitizensSQL lists the requesters of a case holding an active
// portal account.
const requesterCitizensSQL = `
SELECT DISTINCT pa.actor_id
FROM subject_relationship r
JOIN relationship_type rt ON rt.id = r.relationship_type_id AND rt.code = 'CASE_HAS_ACTOR_REQUESTER'
JOIN portal_account pa ON pa.actor_id = r.target_subject_id AND pa.disabled_at IS NULL
WHERE r.source_subject_id = @case_id AND r.deleted_at IS NULL AND r.valid_to IS NULL`

// timelineEntrySQL reads who wrote an entry of the case, its type and the
// event its metadata names (PORTAL_REQUEST_FILED for a filing acknowledgement).
const timelineEntrySQL = `
SELECT created_by, entry_type, COALESCE(metadata->>'event', '') AS event
FROM case_timeline_entry WHERE id = @id AND case_id = @case_id`

// answerRecipientsSQL lists the people assigned to the case's open tasks.
const answerRecipientsSQL = `
SELECT DISTINCT assignee_user_id FROM case_task
WHERE case_id = @case_id AND status IN (1, 2) AND assignee_user_id IS NOT NULL
ORDER BY assignee_user_id`

// caseOwnerSQL reads the owner of the case when it is a known user.
const caseOwnerSQL = `
SELECT rm.owner_user_id FROM record_metadata rm
JOIN app_user u ON u.user_id = rm.owner_user_id
WHERE rm.subject_id = @case_id`

// insertNotificationSQL writes one notification, once per (event, recipient);
// it is mailed unless the relay is off or the person turned the category off.
const insertNotificationSQL = `
INSERT INTO notification (audit_event_id, recipient_id, category, case_id, email_status)
VALUES (@audit_event_id, @recipient_id, @category, @case_id,
        CASE WHEN @mail_enabled::boolean AND COALESCE(
            (SELECT p.email FROM notification_preference p WHERE p.recipient_id = @recipient_id AND p.category = @category), true)
             THEN 'PENDING' ELSE 'SKIPPED' END)
ON CONFLICT (audit_event_id, recipient_id) DO NOTHING`

// --- sender ---------------------------------------------------------------------

// claimToSendSQL leases the next notifications to mail: a sender that dies
// leaves them to another once the lease ends.
const claimToSendSQL = `
UPDATE notification n SET attempts = n.attempts + 1, next_attempt_at = now() + @lease::interval
WHERE n.id IN (
    SELECT id FROM notification
    WHERE email_status = 'PENDING' AND next_attempt_at <= now()
    ORDER BY next_attempt_at, id
    LIMIT @batch
    FOR UPDATE SKIP LOCKED)
RETURNING n.id, n.recipient_id, n.category, n.case_id, n.attempts`

// messageFactsSQL reads what a mail says: the case's reference and title, and
// the recipient's name and current address (an employee's profile, a
// citizen's current e-mail contact, the primary one first; a replaced one is
// ended and kept, never mailed).
const messageFactsSQL = `
SELECT s.business_ref, s.business_ref_namespace, c.title AS case_title,
       COALESCE(CASE WHEN @actor_id::uuid IS NULL
                     THEN (SELECT u.email FROM app_user u WHERE u.user_id = @recipient_id)
                     ELSE (SELECT ac.value FROM actor_contact ac
                           WHERE ac.actor_id = @actor_id::uuid AND ac.contact_type = 6 AND ac.ended_at IS NULL
                           ORDER BY ac.is_primary DESC, ac.created_at, ac.id LIMIT 1) END, '') AS email_to,
       COALESCE(CASE WHEN @actor_id::uuid IS NULL
                     THEN (SELECT u.display_name FROM app_user u WHERE u.user_id = @recipient_id)
                     ELSE (SELECT a.display_name FROM actor a WHERE a.id = @actor_id::uuid) END, '') AS recipient_name
FROM case_file c JOIN subject_ref s ON s.id = c.id
WHERE c.id = @case_id`

// markSentSQL records an accepted e-mail.
const markSentSQL = `
UPDATE notification SET email_status = 'SENT', sent_at = now(), email_to = @email_to, last_error = ''
WHERE id = @id`

// markSkippedSQL records a notification that cannot be mailed (no address).
const markSkippedSQL = `UPDATE notification SET email_status = 'SKIPPED', email_to = '' WHERE id = @id`

// markRetrySQL records a failed attempt: retried at @next_attempt_at, or given
// up when @give_up.
const markRetrySQL = `
UPDATE notification
SET email_status = CASE WHEN @give_up::boolean THEN 'FAILED' ELSE 'PENDING' END,
    next_attempt_at = @next_attempt_at, email_to = @email_to, last_error = left(@last_error, 2000)
WHERE id = @id`

// backlogSQL measures the mails to send and the given-up ones through the
// partial indexes idx_notification_to_send and idx_notification_failed:
// oldest_due_at is the earliest next attempt already due, which keeps growing
// when no sender runs (GLD-112).
const backlogSQL = `
SELECT (SELECT count(*) FROM notification WHERE email_status = 'PENDING') AS pending,
       (SELECT count(*) FROM notification WHERE email_status = 'FAILED') AS failed,
       (SELECT min(next_attempt_at) FROM notification
        WHERE email_status = 'PENDING' AND next_attempt_at <= now()) AS oldest_due_at`

// purgeSQL removes the notifications older than the retention.
const purgeSQL = `DELETE FROM notification WHERE created_at < now() - @retention::interval`

// --- service ----------------------------------------------------------------------

// notificationColumns is the projection of a listed notification, joined to
// its audit event (n), case (c) and subject (s).
const notificationColumns = `
n.id, n.recipient_id, n.category, ae.event_type, n.case_id, s.business_ref, s.business_ref_namespace,
c.title AS case_title, n.created_at, n.read_at, n.email_status, n.email_to, n.attempts, n.last_error`

// citizenCase keeps, for a citizen (@citizen_actor set), the cases it is still
// the requester of: a citizen is never told of a case taken away from it.
const citizenCase = `(@citizen_actor::uuid IS NULL OR EXISTS (
    SELECT 1 FROM subject_relationship r
    JOIN relationship_type rt ON rt.id = r.relationship_type_id AND rt.code = 'CASE_HAS_ACTOR_REQUESTER'
    WHERE r.source_subject_id = n.case_id AND r.target_subject_id = @citizen_actor::uuid
      AND r.deleted_at IS NULL AND r.valid_to IS NULL))`

// listMineSQL pages a person's notifications, newest first, leaving out a
// case an employee may no longer read or a citizen is no longer the requester of.
var listMineSQL = `
SELECT ` + notificationColumns + `
FROM notification n
JOIN audit_event ae ON ae.id = n.audit_event_id
JOIN case_file c ON c.id = n.case_id
JOIN subject_ref s ON s.id = n.case_id
WHERE n.recipient_id = @recipient_id
  AND (NOT @unread_only::boolean OR n.read_at IS NULL)
  AND (@viewer_id::text = '' OR ` + readableCase + `) AND ` + citizenCase + `
ORDER BY n.created_at DESC, n.id DESC
LIMIT @limit OFFSET @offset`

// unreadCountSQL counts a person's unread notifications on the cases listMineSQL keeps.
var unreadCountSQL = `
SELECT count(*) FROM notification n
WHERE n.recipient_id = @recipient_id AND n.read_at IS NULL
  AND (@viewer_id::text = '' OR ` + readableCase + `) AND ` + citizenCase

// markReadSQL marks a person's notifications read: the listed ones, or all.
const markReadSQL = `
UPDATE notification SET read_at = now()
WHERE recipient_id = @recipient_id AND read_at IS NULL
  AND (@all::boolean OR id = ANY(@ids::uuid[]))`

// preferencesSQL reads a person's recorded choices.
const preferencesSQL = `SELECT category, email FROM notification_preference WHERE recipient_id = @recipient_id`

// upsertPreferenceSQL records a person's choice for one category.
const upsertPreferenceSQL = `
INSERT INTO notification_preference (recipient_id, category, email) VALUES (@recipient_id, @category, @email)
ON CONFLICT (recipient_id, category) DO UPDATE SET email = EXCLUDED.email, updated_at = now()`

// listFailedSQL pages the notifications whose e-mail was given up, newest first.
var listFailedSQL = `
SELECT ` + notificationColumns + `
FROM notification n
JOIN audit_event ae ON ae.id = n.audit_event_id
JOIN case_file c ON c.id = n.case_id
JOIN subject_ref s ON s.id = n.case_id
WHERE n.email_status = 'FAILED'
ORDER BY n.created_at DESC, n.id DESC
LIMIT @limit OFFSET @offset`

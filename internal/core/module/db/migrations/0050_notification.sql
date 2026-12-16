-- migrate:up

-- Goéland POC — notifications (roadmap GLD-102).
--
-- The outbox consumer "notifications" writes one notification row per
-- recipient of a business event: a task given to someone or to a unit, an
-- element shared with a citizen, the acknowledgement of a citizen's filing, a
-- citizen's answer. The row is both the log of what was notified and the queue
-- of the e-mail sender; the unique (audit_event_id, recipient_id) makes a
-- redelivered outbox event add nothing (no foreign key to audit_event, like
-- outbox_event: the append-only log must refuse a TRUNCATE itself). A recipient is an internal user
-- (app_user.user_id) or a citizen ("portal:<actor id>", the operator id the
-- portal writes), so the consumer recognises the operator of a change and
-- leaves it out (a citizen's acknowledgement of its own filing aside).
--
-- A unit's tasks are notified to its dispatchers (« aiguilleurs »), a typed
-- relationship USER_DISPATCHES_ORG_UNIT set by administrators like the
-- memberships (GLD-090); a unit without one notifies its members only when it
-- has at most 3 of them.

INSERT INTO relationship_type (code, label, source_kind, target_kind, inverse_label, description, is_directed,
                               role_label, role_label_plural, role_end, role_preposition) VALUES
    ('USER_DISPATCHES_ORG_UNIT', 'Utilisateur aiguilleur de l''unité', 'USER', 'ORG_UNIT', 'Aiguilleur',
     'L''utilisateur répartit les tâches confiées à l''unité et en reçoit les notifications', true,
     'Aiguilleur', 'Aiguilleurs', 'SOURCE', 'de')
ON CONFLICT (code) DO NOTHING;

CREATE TABLE notification (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    audit_event_id  UUID NOT NULL,
    -- recipient_id is an app_user.user_id or "portal:<actor id>".
    recipient_id    TEXT NOT NULL CHECK (length(btrim(recipient_id)) BETWEEN 1 AND 200),
    category        TEXT NOT NULL,
    case_id         UUID NOT NULL REFERENCES case_file (id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at         TIMESTAMPTZ,
    -- email_status: PENDING (to send), SENT, SKIPPED (no address, preference
    -- off, no SMTP configured), FAILED (given up after the attempts).
    email_status    TEXT NOT NULL DEFAULT 'PENDING',
    email_to        TEXT NOT NULL DEFAULT '' CHECK (length(email_to) <= 320),
    attempts        INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at         TIMESTAMPTZ,
    last_error      TEXT NOT NULL DEFAULT '' CHECK (length(last_error) <= 2000),

    CONSTRAINT notification_category_valid
        CHECK (category IN ('TASK_MINE', 'TASK_UNIT', 'CITIZEN_ANSWER', 'SHARE', 'FILED')),
    CONSTRAINT notification_email_status_valid
        CHECK (email_status IN ('PENDING', 'SENT', 'SKIPPED', 'FAILED')),
    CONSTRAINT notification_sent_stamped CHECK ((email_status = 'SENT') = (sent_at IS NOT NULL)),
    CONSTRAINT notification_once UNIQUE (audit_event_id, recipient_id)
);

CREATE INDEX idx_notification_recipient ON notification (recipient_id, created_at DESC, id DESC);
CREATE INDEX idx_notification_unread ON notification (recipient_id) WHERE read_at IS NULL;
CREATE INDEX idx_notification_to_send ON notification (next_attempt_at) WHERE email_status = 'PENDING';
CREATE INDEX idx_notification_failed ON notification (created_at DESC) WHERE email_status = 'FAILED';

-- A person's choice per category: whether the notification is also mailed.
-- No row means the default (mailed); the in-app notification is always kept.
CREATE TABLE notification_preference (
    recipient_id TEXT NOT NULL CHECK (length(btrim(recipient_id)) BETWEEN 1 AND 200),
    category     TEXT NOT NULL,
    email        BOOLEAN NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (recipient_id, category),
    CONSTRAINT notification_preference_category_valid
        CHECK (category IN ('TASK_MINE', 'TASK_UNIT', 'CITIZEN_ANSWER', 'SHARE', 'FILED'))
);

-- migrate:down

DROP TABLE IF EXISTS notification_preference;
DROP TABLE IF EXISTS notification;
-- Dispatcher edges written since keep their type: delete it only when unused.
DELETE FROM relationship_type t WHERE t.code = 'USER_DISPATCHES_ORG_UNIT'
    AND NOT EXISTS (SELECT 1 FROM subject_relationship r WHERE r.relationship_type_id = t.id);

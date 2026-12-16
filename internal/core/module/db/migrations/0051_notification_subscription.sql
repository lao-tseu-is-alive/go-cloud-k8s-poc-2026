-- migrate:up

-- Goéland POC — notification subscriptions (roadmap GLD-111).
--
-- An employee subscribes, for itself only, to one case or to every case of a
-- type, choosing the events it wants (events, a subset of the vocabulary
-- below). The consumer "notifications" writes a SUBSCRIPTION notification per
-- subscriber, after the notifications by role (one row per event and person:
-- the role's, immediate, wins). The bell shows it at once; its mail waits in a
-- digest: digest rows are mailed together, one mail per person and period,
-- next_attempt_at holding the end of the person's period
-- (notification_digest, 24 h at 07:00 Europe/Zurich by default).
--
-- A subscription is a personal setting like notification_preference: changed
-- and deleted without an audit event (unsubscribing deletes the row).

ALTER TABLE notification DROP CONSTRAINT notification_category_valid;
ALTER TABLE notification ADD CONSTRAINT notification_category_valid
    CHECK (category IN ('TASK_MINE', 'TASK_UNIT', 'CITIZEN_ANSWER', 'SHARE', 'FILED', 'SUBSCRIPTION'));
-- digest: mailed with the person's other due digest rows in one mail.
ALTER TABLE notification ADD COLUMN digest BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE notification_preference DROP CONSTRAINT notification_preference_category_valid;
ALTER TABLE notification_preference ADD CONSTRAINT notification_preference_category_valid
    CHECK (category IN ('TASK_MINE', 'TASK_UNIT', 'CITIZEN_ANSWER', 'SHARE', 'FILED', 'SUBSCRIPTION'));

CREATE TABLE notification_subscription (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      TEXT NOT NULL REFERENCES app_user (user_id),
    -- Exactly one of case_id (one case) and case_type_id (every case of a type).
    case_id      UUID REFERENCES case_file (id),
    case_type_id UUID REFERENCES case_type (id),
    events       TEXT[] NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT notification_subscription_one_target CHECK ((case_id IS NULL) <> (case_type_id IS NULL)),
    CONSTRAINT notification_subscription_events_valid CHECK (
        cardinality(events) BETWEEN 1 AND 8
        AND events <@ ARRAY['ENTRY_ADDED', 'ENTRY_VALIDATED', 'DOCUMENT_ADDED', 'CASE_STATUS', 'TASK',
                            'CIRCULATION_ANSWER', 'CITIZEN_ANSWER', 'CASE_OPENED']::text[]),
    -- A case exists already: only a type subscription follows new cases.
    CONSTRAINT notification_subscription_opened_by_type CHECK (case_id IS NULL OR NOT 'CASE_OPENED' = ANY (events))
);

CREATE UNIQUE INDEX uq_notification_subscription_case ON notification_subscription (user_id, case_id) WHERE case_id IS NOT NULL;
CREATE UNIQUE INDEX uq_notification_subscription_type ON notification_subscription (user_id, case_type_id) WHERE case_type_id IS NOT NULL;
CREATE INDEX idx_notification_subscription_case ON notification_subscription (case_id) WHERE case_id IS NOT NULL;
CREATE INDEX idx_notification_subscription_type ON notification_subscription (case_type_id) WHERE case_type_id IS NOT NULL;

-- A person's digest period; no row means the default (24 h at 07:00).
CREATE TABLE notification_digest (
    recipient_id TEXT PRIMARY KEY REFERENCES app_user (user_id),
    period_hours INTEGER NOT NULL CHECK (period_hours BETWEEN 1 AND 168),
    send_hour    INTEGER NOT NULL CHECK (send_hour BETWEEN 0 AND 23),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- migrate:down

DROP TABLE IF EXISTS notification_digest;
DROP TABLE IF EXISTS notification_subscription;
DELETE FROM notification_preference WHERE category = 'SUBSCRIPTION';
ALTER TABLE notification_preference DROP CONSTRAINT notification_preference_category_valid;
ALTER TABLE notification_preference ADD CONSTRAINT notification_preference_category_valid
    CHECK (category IN ('TASK_MINE', 'TASK_UNIT', 'CITIZEN_ANSWER', 'SHARE', 'FILED'));
DELETE FROM notification WHERE category = 'SUBSCRIPTION';
ALTER TABLE notification DROP COLUMN digest;
ALTER TABLE notification DROP CONSTRAINT notification_category_valid;
ALTER TABLE notification ADD CONSTRAINT notification_category_valid
    CHECK (category IN ('TASK_MINE', 'TASK_UNIT', 'CITIZEN_ANSWER', 'SHARE', 'FILED'));

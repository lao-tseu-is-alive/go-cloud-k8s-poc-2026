-- migrate:up

-- Goéland POC — who handed over the bytes of a content blob (roadmap GLD-104).
--
-- Content is deduplicated: identical bytes uploaded twice give the same
-- content_blob, whose created_by names only the first uploader. A document or
-- a version may take a blob only when its operator uploaded those bytes (any
-- upload of them, recorded here) or may read a live document already holding
-- them: a blob id learnt elsewhere (an audit, an export manifest, a document
-- read before its access was withdrawn) no longer gives the content.
--
-- One row per (blob, uploader), refreshed on every identical upload.

CREATE TABLE content_upload (
    content_blob_id UUID NOT NULL REFERENCES content_blob (id),
    uploaded_by     TEXT NOT NULL CHECK (uploaded_by <> ''),
    uploaded_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (content_blob_id, uploaded_by)
);

-- The first uploader of every blob registered before this migration.
INSERT INTO content_upload (content_blob_id, uploaded_by, uploaded_at)
SELECT id, created_by, coalesce(uploaded_at, created_at)
FROM content_blob
WHERE created_by <> '';

-- migrate:down

DROP TABLE IF EXISTS content_upload;

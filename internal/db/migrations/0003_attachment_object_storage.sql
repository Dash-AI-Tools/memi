-- Image attachments may live in an S3-compatible bucket (SeaweedFS). Each row
-- keeps its bytes in exactly one place: content (PostgreSQL) or storage_key.
ALTER TABLE attachments ALTER COLUMN content DROP NOT NULL;
ALTER TABLE attachments ADD COLUMN storage_key text UNIQUE;
ALTER TABLE attachments ADD CONSTRAINT attachments_one_store
    CHECK ((content IS NULL) <> (storage_key IS NULL));

-- Objects whose attachment rows are gone. Rows are queued in the deleting
-- transaction (including cascades from entries, collections and users) and
-- removed from the bucket by a background worker that retries until it can.
CREATE TABLE attachment_object_deletions (
    storage_key text PRIMARY KEY,
    enqueued_at timestamptz NOT NULL DEFAULT now(),
    attempts    integer NOT NULL DEFAULT 0,
    last_error  text
);

CREATE FUNCTION queue_attachment_object_deletion() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO attachment_object_deletions (storage_key) VALUES (OLD.storage_key)
    ON CONFLICT (storage_key) DO NOTHING;
    RETURN NULL;
END;
$$;

CREATE TRIGGER attachments_queue_object_deletion
    AFTER DELETE ON attachments
    FOR EACH ROW WHEN (OLD.storage_key IS NOT NULL)
    EXECUTE FUNCTION queue_attachment_object_deletion();

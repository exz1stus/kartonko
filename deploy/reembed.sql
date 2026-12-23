-- Queues every image for embedding again. Run it after changing the embedding
-- model; the worker picks the jobs up on its own.
BEGIN;

INSERT INTO jobs (image_id, kind, status, attempts, available_at, created_at, updated_at)
SELECT id, 'embed_image', 'pending', 0, now(), now(), now()
FROM image_metadata
WHERE deleted_at IS NULL
ON CONFLICT (image_id, kind) DO UPDATE
SET status = 'pending', attempts = 0, last_error = '', available_at = now(), updated_at = now();

UPDATE image_metadata SET embedding_status = 'pending' WHERE deleted_at IS NULL;

COMMIT;

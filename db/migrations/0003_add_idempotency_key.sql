-- Idempotency key for deployments: a retry with the same key returns the
-- original row instead of creating a duplicate. A new key means a new
-- deployment, so rollbacks still work.
ALTER TABLE deployments ADD COLUMN idempotency_key TEXT UNIQUE;

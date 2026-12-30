BEGIN;
ALTER TABLE deployments DROP CONSTRAINT deployments_status_check;
ALTER TABLE deployments ADD CONSTRAINT deployments_status_check
  CHECK (status IN ('healthy', 'deploying', 'failed', 'queued', 'rolled_back', 'rollback_failed'));
COMMIT;

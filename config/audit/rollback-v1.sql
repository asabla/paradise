-- Apply after the last installed lifecycle migration, including optional settings.
-- Preserve every previously accepted operation and its Kubernetes event rules.
BEGIN;
DO $migration$
DECLARE observed text;
BEGIN
 SELECT pg_get_expr(conbin,conrelid) INTO STRICT observed FROM pg_constraint
 WHERE conrelid='paradise_audit.lifecycle_events'::regclass AND conname='lifecycle_events_operation_check' AND contype='c';
 ALTER TABLE paradise_audit.lifecycle_events DROP CONSTRAINT lifecycle_events_operation_check;
 EXECUTE format('ALTER TABLE paradise_audit.lifecycle_events ADD CONSTRAINT lifecycle_events_operation_check CHECK ((%s) OR (operation=%L AND source_at IS NULL AND effective_subject IS NULL AND event_stage IS NULL))', observed,'agent.rollback');
END $migration$;
COMMIT;

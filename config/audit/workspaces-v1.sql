BEGIN;
ALTER TABLE paradise_audit.lifecycle_events DROP CONSTRAINT lifecycle_events_operation_check;
ALTER TABLE paradise_audit.lifecycle_events ADD CONSTRAINT lifecycle_events_operation_check
    CHECK (operation IN ('agent.retire','workspace.create','workspace.stop','workspace.resume','workspace.retire'));
COMMIT;

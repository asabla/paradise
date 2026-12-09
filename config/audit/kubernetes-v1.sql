-- Install after workspaces-v1.sql and read-v1.sql as the migration owner.
BEGIN;
ALTER TABLE paradise_audit.lifecycle_events
    ADD COLUMN source_at timestamptz,
    ADD COLUMN effective_subject text,
    ADD COLUMN event_stage text CHECK(event_stage IN ('ResponseStarted','ResponseComplete'));
ALTER TABLE paradise_audit.lifecycle_events DROP CONSTRAINT lifecycle_events_operation_check;
ALTER TABLE paradise_audit.lifecycle_events ADD CONSTRAINT lifecycle_events_operation_check CHECK (
    (source_at IS NULL AND effective_subject IS NULL AND event_stage IS NULL
      AND operation IN ('agent.retire','workspace.create','workspace.stop','workspace.resume','workspace.retire'))
    OR (source_at IS NOT NULL AND effective_subject IS NOT NULL AND event_stage IS NOT NULL
      AND operation ~ '^kube\.(secret|policy|role|rolebinding)\.(get|list|watch|create|update|patch|delete|deletecollection)$')
);
CREATE UNIQUE INDEX one_kube_stage ON paradise_audit.lifecycle_events (issuer,request_id,event_stage)
    WHERE event_stage IS NOT NULL;
GRANT INSERT (source_at,effective_subject,event_stage) ON paradise_audit.lifecycle_events TO :"writer_role";

CREATE OR REPLACE FUNCTION paradise_audit.prune_expired() RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE removed bigint;
BEGIN
    DELETE FROM paradise_audit.lifecycle_events
     WHERE least(recorded_at,source_at) <= statement_timestamp() - (
       SELECT seconds * interval '1 second' FROM paradise_audit.retention WHERE singleton
     );
    GET DIAGNOSTICS removed = ROW_COUNT;
    RETURN removed;
END $$;
CREATE OR REPLACE VIEW paradise_audit.project_events WITH (security_barrier = true) AS
SELECT e.event_id,e.recorded_at,e.issuer,e.subject,e.project,e.operation,e.agent,e.target_uid,e.resource_version,e.request_id,e.result,
       e.source_at,e.effective_subject,e.event_stage
FROM paradise_audit.lifecycle_events e
JOIN paradise_audit.read_grants g ON g.project=e.project AND g.login=session_user
CROSS JOIN paradise_audit.retention r
WHERE r.singleton AND least(e.recorded_at,e.source_at)>statement_timestamp()-r.seconds*interval '1 second';
COMMIT;

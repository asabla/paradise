-- Apply after deployments-v1.sql as the audit migration owner.
BEGIN;
ALTER TABLE paradise_audit.lifecycle_events DROP CONSTRAINT lifecycle_events_operation_check;
ALTER TABLE paradise_audit.lifecycle_events ADD CONSTRAINT lifecycle_events_operation_check CHECK (
    (source_at IS NULL AND effective_subject IS NULL AND event_stage IS NULL
      AND operation IN ('agent.retire','agent.submit','agent.update','membership.set','membership.remove','workspace.create','workspace.stop','workspace.resume','workspace.retire',
                        'run.approval','run.approval.allow','run.approval.deny'))
    OR (source_at IS NOT NULL AND effective_subject IS NOT NULL AND event_stage IS NOT NULL
      AND operation ~ '^kube\.(secret|policy|role|rolebinding)\.(get|list|watch|create|update|patch|delete|deletecollection)$')
);
CREATE VIEW paradise_audit.project_retention WITH (security_barrier=true) AS
SELECT g.project,r.seconds FROM paradise_audit.read_grants g CROSS JOIN paradise_audit.retention r
WHERE g.login=session_user AND r.singleton;
REVOKE ALL ON paradise_audit.project_retention FROM PUBLIC;
COMMIT;

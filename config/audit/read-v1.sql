-- Install once as the v1 audit migration owner.
BEGIN;
CREATE TABLE paradise_audit.read_grants (
    login name PRIMARY KEY,
    project text NOT NULL CHECK (project <> '')
);
CREATE INDEX lifecycle_events_project_id ON paradise_audit.lifecycle_events (project, event_id);
CREATE VIEW paradise_audit.project_events WITH (security_barrier = true) AS
SELECT e.event_id, e.recorded_at, e.issuer, e.subject, e.project, e.operation,
       e.agent, e.target_uid, e.resource_version, e.request_id, e.result
FROM paradise_audit.lifecycle_events e
JOIN paradise_audit.read_grants g ON g.project=e.project AND g.login=session_user
CROSS JOIN paradise_audit.retention r
WHERE r.singleton AND e.recorded_at > statement_timestamp() - r.seconds * interval '1 second';
REVOKE ALL ON paradise_audit.read_grants, paradise_audit.project_events FROM PUBLIC;
COMMIT;

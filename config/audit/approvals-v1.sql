-- Install after kubernetes-v1.sql as the migration owner.
BEGIN;
CREATE TABLE paradise_audit.approval_grants (
    login name PRIMARY KEY,
    project text NOT NULL CHECK (project ~ '^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$')
);
REVOKE ALL ON paradise_audit.approval_grants FROM PUBLIC;
ALTER TABLE paradise_audit.lifecycle_events DROP CONSTRAINT lifecycle_events_operation_check;
ALTER TABLE paradise_audit.lifecycle_events ADD CONSTRAINT lifecycle_events_operation_check CHECK (
    (source_at IS NULL AND effective_subject IS NULL AND event_stage IS NULL
      AND operation IN ('agent.retire','workspace.create','workspace.stop','workspace.resume','workspace.retire',
                        'run.approval','run.approval.allow','run.approval.deny'))
    OR (source_at IS NOT NULL AND effective_subject IS NOT NULL AND event_stage IS NOT NULL
      AND operation ~ '^kube\.(secret|policy|role|rolebinding)\.(get|list|watch|create|update|patch|delete|deletecollection)$')
);
CREATE FUNCTION paradise_audit.approval_project() RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT project FROM paradise_audit.approval_grants WHERE login=session_user
$$;
CREATE FUNCTION paradise_audit.record_approval(
    p_project text, p_issuer text, p_subject text, p_run uuid, p_approval uuid,
    p_request uuid, p_operation text, p_result text
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF p_project IS NULL OR p_project IS DISTINCT FROM paradise_audit.approval_project()
       OR p_operation NOT IN ('run.approval','run.approval.allow','run.approval.deny')
       OR p_result NOT IN ('received','denied','invalid','accepted','conflict','unavailable')
       OR length(p_issuer)>2048 OR length(p_subject)>2048 THEN
        RAISE EXCEPTION 'invalid project approval event';
    END IF;
    INSERT INTO paradise_audit.lifecycle_events
      (issuer,subject,project,operation,agent,target_uid,resource_version,request_id,result)
    VALUES (p_issuer,p_subject,p_project,p_operation,'run',coalesce(p_run::text,''),coalesce(p_approval::text,''),p_request,p_result);
END $$;
REVOKE ALL ON FUNCTION paradise_audit.approval_project(), paradise_audit.record_approval(text,text,text,uuid,uuid,uuid,text,text) FROM PUBLIC;
COMMIT;

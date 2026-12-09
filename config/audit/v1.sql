-- Install once as the database migration owner using psql -v ON_ERROR_STOP=1.
-- writer_role must be an existing dedicated login, distinct from the owner.
BEGIN;
CREATE SCHEMA paradise_audit;
REVOKE ALL ON SCHEMA paradise_audit FROM PUBLIC;

CREATE TABLE paradise_audit.retention (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    seconds bigint NOT NULL CHECK (seconds BETWEEN 1 AND 9223372036)
);
INSERT INTO paradise_audit.retention (seconds) VALUES (:'retention_seconds'::bigint);

CREATE TABLE paradise_audit.lifecycle_events (
    event_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    issuer text NOT NULL CHECK (issuer <> ''),
    subject text NOT NULL CHECK (subject <> ''),
    project text NOT NULL CHECK (project <> ''),
    operation text NOT NULL CHECK (operation = 'agent.retire'),
    agent text NOT NULL CHECK (agent <> ''),
    target_uid text NOT NULL,
    resource_version text NOT NULL,
    request_id uuid NOT NULL,
    result text NOT NULL CHECK (result IN ('received','denied','invalid','accepted','complete','conflict','unavailable'))
);
CREATE INDEX lifecycle_events_time ON paradise_audit.lifecycle_events (recorded_at);
CREATE INDEX lifecycle_events_request ON paradise_audit.lifecycle_events (project, request_id);

CREATE FUNCTION paradise_audit.prune_expired() RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    removed bigint;
BEGIN
    DELETE FROM paradise_audit.lifecycle_events
    WHERE recorded_at <= statement_timestamp() - (
        SELECT seconds * interval '1 second' FROM paradise_audit.retention WHERE singleton
    );
    GET DIAGNOSTICS removed = ROW_COUNT;
    RETURN removed;
END
$$;
REVOKE ALL ON FUNCTION paradise_audit.prune_expired() FROM PUBLIC;
GRANT USAGE ON SCHEMA paradise_audit TO :"writer_role";
GRANT INSERT (issuer,subject,project,operation,agent,target_uid,resource_version,request_id,result)
    ON paradise_audit.lifecycle_events TO :"writer_role";
GRANT SELECT ON paradise_audit.retention TO :"writer_role";
GRANT EXECUTE ON FUNCTION paradise_audit.prune_expired() TO :"writer_role";
COMMIT;

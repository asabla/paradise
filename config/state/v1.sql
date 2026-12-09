-- Install as migration owner in a new, dedicated project database.
BEGIN;
SELECT (current_database() = :'project_database'
        AND current_database() NOT IN ('postgres','template0','template1')
        AND current_user <> :'writer_role'
        AND EXISTS (SELECT FROM pg_roles WHERE rolname=:'writer_role' AND NOT rolsuper AND NOT rolcreaterole AND NOT rolcreatedb)
        AND NOT pg_has_role(:'writer_role',current_user,'MEMBER')
        AND NOT EXISTS (SELECT FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
                        WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema')
       ) AS dedicated_empty_database \gset
\if :dedicated_empty_database
\else
  DO $$ BEGIN RAISE EXCEPTION 'expected the named empty project database and a separate unprivileged writer'; END $$;
\endif
REVOKE ALL ON DATABASE :"project_database" FROM PUBLIC;
GRANT CONNECT ON DATABASE :"project_database" TO :"writer_role";
REVOKE ALL ON SCHEMA public FROM PUBLIC;
CREATE SCHEMA paradise_state;
REVOKE ALL ON SCHEMA paradise_state FROM PUBLIC;
CREATE TABLE paradise_state.project (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    name text NOT NULL CHECK (name <> ''),
    schema_version integer NOT NULL CHECK (schema_version = 1)
);
INSERT INTO paradise_state.project (name,schema_version) VALUES (:'project_name',1);
CREATE TABLE paradise_state.sessions (
    session_id text PRIMARY KEY CHECK (session_id <> ''),
    revision bigint NOT NULL CHECK (revision >= 0)
);
CREATE TABLE paradise_state.checkpoints (
    session_id text NOT NULL REFERENCES paradise_state.sessions,
    revision bigint NOT NULL CHECK (revision > 0),
    request_id uuid NOT NULL,
    format text NOT NULL CHECK (format <> ''),
    format_version integer NOT NULL CHECK (format_version > 0),
    payload bytea NOT NULL,
    artifact_sha256 text,
    artifact_bytes bigint,
    PRIMARY KEY (session_id,revision),
    UNIQUE (session_id,request_id),
    CHECK ((artifact_sha256 IS NULL AND artifact_bytes IS NULL) OR
           (artifact_sha256 IS NOT NULL AND artifact_sha256 ~ '^[0-9a-f]{64}$' AND
            artifact_bytes IS NOT NULL AND artifact_bytes >= 0))
);

CREATE FUNCTION paradise_state.append_checkpoint(
    p_session text, p_request uuid, p_expected bigint, p_format text,
    p_format_version integer, p_payload bytea, p_artifact_sha256 text, p_artifact_bytes bigint
) RETURNS bigint LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    head bigint;
    prior paradise_state.checkpoints%ROWTYPE;
BEGIN
    INSERT INTO paradise_state.sessions (session_id,revision) VALUES (p_session,0)
        ON CONFLICT (session_id) DO NOTHING;
    SELECT revision INTO STRICT head FROM paradise_state.sessions
        WHERE session_id=p_session FOR UPDATE;
    SELECT * INTO prior FROM paradise_state.checkpoints
        WHERE session_id=p_session AND request_id=p_request;
    IF FOUND THEN
        IF (prior.revision-1,prior.format,prior.format_version,prior.payload,prior.artifact_sha256,prior.artifact_bytes)
             IS DISTINCT FROM (p_expected,p_format,p_format_version,p_payload,p_artifact_sha256,p_artifact_bytes) THEN
            RAISE EXCEPTION 'request ID was used for a different write' USING ERRCODE='P5002';
        END IF;
        RETURN prior.revision;
    END IF;
    IF p_expected IS DISTINCT FROM head THEN
        RAISE EXCEPTION 'checkpoint revision conflict' USING ERRCODE='P5001';
    END IF;
    INSERT INTO paradise_state.checkpoints VALUES
        (p_session,head+1,p_request,p_format,p_format_version,p_payload,p_artifact_sha256,p_artifact_bytes);
    UPDATE paradise_state.sessions SET revision=head+1 WHERE session_id=p_session;
    RETURN head+1;
END
$$;
REVOKE ALL ON FUNCTION paradise_state.append_checkpoint(text,uuid,bigint,text,integer,bytea,text,bigint) FROM PUBLIC;
GRANT USAGE ON SCHEMA paradise_state TO :"writer_role";
GRANT SELECT ON ALL TABLES IN SCHEMA paradise_state TO :"writer_role";
GRANT EXECUTE ON FUNCTION paradise_state.append_checkpoint(text,uuid,bigint,text,integer,bytea,text,bigint) TO :"writer_role";
COMMIT;

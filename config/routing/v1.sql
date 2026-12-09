-- Install in the project's state database as the owner. Workload credentials
-- receive no access to routing tables or functions.
BEGIN;
SELECT (current_database() = :'project_database'
 AND EXISTS (SELECT FROM paradise_state.project WHERE singleton AND name = :'project_name' AND schema_version = 1)
 AND (SELECT count(*) = 2 FROM pg_roles WHERE rolname IN (:'operator_role', :'router_role')
      AND NOT rolsuper AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolreplication AND NOT rolbypassrls)
 AND NOT pg_has_role(:'writer_role',:'operator_role','MEMBER')
 AND NOT pg_has_role(:'writer_role',:'router_role','MEMBER')
 AND NOT pg_has_role(:'operator_role',current_user,'MEMBER')
 AND NOT pg_has_role(:'router_role',current_user,'MEMBER')
 AND NOT pg_has_role(:'router_role',:'operator_role','MEMBER')
 AND NOT pg_has_role(:'operator_role',:'router_role','MEMBER')) AS correct_binding \gset
\if :correct_binding
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected the project database and separate restricted operator and router'; END $$;
\endif

CREATE SCHEMA paradise_routing;
REVOKE ALL ON SCHEMA paradise_routing FROM PUBLIC;
CREATE TABLE paradise_routing.agents (
    agent uuid PRIMARY KEY,
    revision bigint NOT NULL DEFAULT 0,
    current_release uuid
);
CREATE TABLE paradise_routing.workers (
    agent uuid NOT NULL REFERENCES paradise_routing.agents,
    release uuid NOT NULL,
    worker uuid NOT NULL,
    retired boolean NOT NULL DEFAULT false,
    PRIMARY KEY (agent, release),
    UNIQUE (worker)
);
ALTER TABLE paradise_routing.agents ADD FOREIGN KEY (agent, current_release)
    REFERENCES paradise_routing.workers (agent, release);
CREATE TABLE paradise_routing.sessions (
    agent uuid NOT NULL,
    session uuid NOT NULL,
    release uuid NOT NULL,
    finished boolean NOT NULL DEFAULT false,
    PRIMARY KEY (agent, session),
    FOREIGN KEY (agent, release) REFERENCES paradise_routing.workers
);
CREATE INDEX ON paradise_routing.sessions (agent, release) WHERE NOT finished;

CREATE FUNCTION paradise_routing.stage(a uuid, r uuid, w uuid)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    INSERT INTO paradise_routing.agents (agent) VALUES (a) ON CONFLICT DO NOTHING;
    PERFORM FROM paradise_routing.agents WHERE agent=a FOR UPDATE;
    INSERT INTO paradise_routing.workers (agent,release,worker) VALUES (a,r,w) ON CONFLICT (agent,release) DO NOTHING;
    IF NOT EXISTS (SELECT FROM paradise_routing.workers WHERE agent=a AND release=r AND worker=w AND NOT retired) THEN
        RAISE EXCEPTION 'release already bound or retired';
    END IF;
END $$;

-- The caller first verifies the live worker UID, admitted artifact, protocol
-- and current readiness. An observed revision prevents a delayed promotion.
CREATE FUNCTION paradise_routing.promote(a uuid, r uuid, w uuid, expected bigint)
RETURNS bigint LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE head paradise_routing.agents%ROWTYPE;
BEGIN
    SELECT * INTO STRICT head FROM paradise_routing.agents WHERE agent=a FOR UPDATE;
    IF head.revision IS DISTINCT FROM expected THEN RAISE EXCEPTION 'routing revision changed'; END IF;
    IF NOT EXISTS (SELECT FROM paradise_routing.workers WHERE agent=a AND release=r AND worker=w AND NOT retired) THEN
        RAISE EXCEPTION 'worker is unavailable';
    END IF;
    IF head.current_release = r THEN RETURN head.revision; END IF;
    UPDATE paradise_routing.agents SET current_release=r, revision=revision+1 WHERE agent=a RETURNING revision INTO head.revision;
    RETURN head.revision;
END $$;

CREATE FUNCTION paradise_routing.bind_session(a uuid, s uuid)
RETURNS TABLE(release_uid uuid, worker_uid uuid) LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE target uuid;
BEGIN
    SELECT current_release INTO STRICT target FROM paradise_routing.agents WHERE agent=a FOR UPDATE;
    INSERT INTO paradise_routing.sessions (agent,session,release)
        SELECT a,s,target WHERE target IS NOT NULL ON CONFLICT DO NOTHING;
    RETURN QUERY SELECT w.release,w.worker FROM paradise_routing.sessions b
        JOIN paradise_routing.workers w USING (agent,release)
        WHERE b.agent=a AND b.session=s AND NOT b.finished AND NOT w.retired;
    IF NOT FOUND THEN RAISE EXCEPTION 'session has ended or no release is available'; END IF;
END $$;

CREATE FUNCTION paradise_routing.finish_session(a uuid, s uuid, r uuid)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    PERFORM FROM paradise_routing.agents WHERE agent=a FOR UPDATE;
    UPDATE paradise_routing.sessions SET finished=true WHERE agent=a AND session=s AND release=r;
    IF NOT FOUND THEN RAISE EXCEPTION 'session binding does not match'; END IF;
END $$;

CREATE FUNCTION paradise_routing.retire(a uuid, r uuid, w uuid)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE head paradise_routing.agents%ROWTYPE;
BEGIN
    SELECT * INTO STRICT head FROM paradise_routing.agents WHERE agent=a FOR UPDATE;
    IF head.current_release=r OR EXISTS (SELECT FROM paradise_routing.sessions WHERE agent=a AND release=r AND NOT finished) THEN
        RAISE EXCEPTION 'release serves current traffic or active sessions';
    END IF;
    UPDATE paradise_routing.workers SET retired=true WHERE agent=a AND release=r AND worker=w;
    IF NOT FOUND THEN RAISE EXCEPTION 'worker binding does not match'; END IF;
END $$;

REVOKE ALL ON ALL FUNCTIONS IN SCHEMA paradise_routing FROM PUBLIC;
GRANT CONNECT ON DATABASE :"project_database" TO :"operator_role", :"router_role";
GRANT USAGE ON SCHEMA paradise_routing TO :"operator_role", :"router_role";
GRANT SELECT ON paradise_routing.agents, paradise_routing.workers TO :"operator_role";
GRANT EXECUTE ON FUNCTION paradise_routing.stage(uuid,uuid,uuid), paradise_routing.promote(uuid,uuid,uuid,bigint),
    paradise_routing.retire(uuid,uuid,uuid) TO :"operator_role";
GRANT EXECUTE ON FUNCTION paradise_routing.bind_session(uuid,uuid), paradise_routing.finish_session(uuid,uuid,uuid) TO :"router_role";
COMMIT;

-- Install in the project's state database after the routing instance migration.
BEGIN;
SELECT (current_database() = :'project_database'
 AND paradise_routing.project_name() = :'project_name'
 AND has_function_privilege(:'router_role','paradise_routing.pin_instance(uuid,uuid,uuid,uuid,text)','EXECUTE')
 AND EXISTS (SELECT FROM pg_roles WHERE rolname=:'ingress_role' AND rolcanlogin AND NOT rolsuper
      AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolreplication AND NOT rolbypassrls)
 AND NOT pg_has_role(:'ingress_role',current_user,'MEMBER')
 AND NOT pg_has_role(:'ingress_role',:'router_role','MEMBER')
 AND NOT pg_has_role(:'writer_role',:'ingress_role','MEMBER')
 AND NOT pg_has_role(:'router_role',:'ingress_role','MEMBER')) AS scoped \gset
\if :scoped
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected the configured project database and separate trace roles'; END $$;
\endif

CREATE SCHEMA paradise_trace;
REVOKE ALL ON SCHEMA paradise_trace FROM PUBLIC;
CREATE TABLE paradise_trace.runs (
    run_id uuid PRIMARY KEY,
    agent uuid NOT NULL,
    session_id uuid NOT NULL,
    release_id uuid NOT NULL,
    pod uuid NOT NULL,
    container_id text NOT NULL,
    issuer text NOT NULL CHECK (length(issuer) BETWEEN 1 AND 2048),
    subject text NOT NULL CHECK (length(subject) BETWEEN 1 AND 255),
    trace_id uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    root_span text NOT NULL DEFAULT substr(replace(gen_random_uuid()::text,'-',''),1,16),
    FOREIGN KEY (agent,session_id) REFERENCES paradise_routing.sessions(agent,session),
    FOREIGN KEY (agent,release_id) REFERENCES paradise_routing.workers(agent,release)
);

-- The trusted dispatcher supplies the observed runtime-issued run handle and
-- verified caller. Release identity is derived exclusively from an active pin.
CREATE FUNCTION paradise_trace.record_run(a uuid, s uuid, p uuid, incarnation text, r uuid, identity_issuer text, identity_subject text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE binding paradise_routing.sessions%ROWTYPE;
BEGIN
    SELECT * INTO STRICT binding FROM paradise_routing.sessions
      WHERE agent=a AND session=s AND pod_uid=p AND container_id=incarnation FOR SHARE;
    IF NOT binding.finished THEN
        INSERT INTO paradise_trace.runs (run_id,agent,session_id,release_id,pod,container_id,issuer,subject)
          VALUES (r,a,s,binding.release,p,incarnation,identity_issuer,identity_subject)
          ON CONFLICT (run_id) DO NOTHING;
    END IF;
    IF NOT EXISTS (SELECT FROM paradise_trace.runs WHERE run_id=r AND agent=a AND session_id=s
        AND release_id=binding.release AND pod=p AND container_id=incarnation
        AND issuer=identity_issuer AND subject=identity_subject) THEN
        RAISE EXCEPTION 'run identity unavailable or conflicts with original binding';
    END IF;
END $$;

CREATE FUNCTION paradise_trace.lookup_run(r uuid, who_issued text, who_owns text)
RETURNS TABLE(project_name text, agent_uid uuid, release_uid uuid, session_uid uuid, trace_id text, root_span text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
    SELECT p.name,b.agent,b.release_id,b.session_id,replace(b.trace_id::text,'-',''),b.root_span
      FROM paradise_trace.runs b CROSS JOIN paradise_state.project p
      WHERE p.singleton AND p.schema_version=1 AND b.run_id=r AND b.issuer=who_issued AND b.subject=who_owns
$$;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA paradise_trace FROM PUBLIC;
GRANT CONNECT ON DATABASE :"project_database" TO :"ingress_role";
GRANT USAGE ON SCHEMA paradise_trace TO :"router_role", :"ingress_role";
GRANT EXECUTE ON FUNCTION paradise_trace.record_run(uuid,uuid,uuid,text,uuid,text,text) TO :"router_role";
GRANT EXECUTE ON FUNCTION paradise_trace.lookup_run(uuid,text,text) TO :"ingress_role";
COMMIT;

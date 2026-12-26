-- Apply to an existing project checkpoint database as its migration owner.
BEGIN;
SELECT current_database()=:'project_database' AND :'reader_role'<>:'writer_role'
 AND EXISTS(SELECT FROM paradise_state.project WHERE singleton AND name=:'project_name' AND schema_version=1)
 AND has_function_privilege(:'writer_role','paradise_state.append_checkpoint(text,uuid,bigint,text,integer,bytea,text,bigint)','EXECUTE')
 AND EXISTS(SELECT FROM pg_roles r WHERE rolname=:'reader_role' AND rolcanlogin
    AND NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls)
    AND NOT EXISTS(SELECT FROM pg_auth_members WHERE member=r.oid OR roleid=r.oid)
    AND NOT has_schema_privilege(r.oid,'paradise_state','CREATE')
    AND NOT has_any_column_privilege(r.oid,'paradise_state.checkpoints','SELECT,INSERT,UPDATE')
    AND NOT has_table_privilege(r.oid,'paradise_state.checkpoints','DELETE,TRUNCATE')
    AND NOT has_function_privilege(r.oid,'paradise_state.append_checkpoint(text,uuid,bigint,text,integer,bytea,text,bigint)','EXECUTE')
 ) AS scoped \gset
\if :scoped
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected the project checkpoint writer and a dedicated history login'; END $$;
\endif

CREATE TABLE paradise_state.runtime_sessions (
 checkpoint_key text PRIMARY KEY REFERENCES paradise_state.sessions(session_id),
 owner_key text COLLATE "C" NOT NULL CHECK(owner_key ~ '^[0-9a-f]{64}$'),
 session_uid uuid NOT NULL,
 release_uid uuid NOT NULL,
 UNIQUE(owner_key,session_uid,release_uid)
);
CREATE TABLE paradise_state.runtime_checkpoints (
 checkpoint_key text NOT NULL REFERENCES paradise_state.runtime_sessions,
 revision bigint NOT NULL,
 process_uid uuid NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(checkpoint_key,revision),
 FOREIGN KEY(checkpoint_key,revision) REFERENCES paradise_state.checkpoints(session_id,revision)
);
REVOKE ALL ON paradise_state.runtime_sessions,paradise_state.runtime_checkpoints FROM PUBLIC;

CREATE FUNCTION paradise_state.append_runtime_checkpoint(
  checkpoint text, run uuid, expected bigint, result bytea, owner_ref text,
  session_id uuid, release_id uuid, process_id uuid
) RETURNS bigint LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE saved bigint;
BEGIN
 IF checkpoint !~ '^runtime-v1:[0-9a-f]{64}$' OR octet_length(result)>65536 THEN
   RAISE EXCEPTION 'invalid runtime checkpoint';
 END IF;
 saved := paradise_state.append_checkpoint(checkpoint,run,expected,'paradise.runtime.completed-result',1,result,NULL,NULL);
 INSERT INTO paradise_state.runtime_sessions(checkpoint_key,owner_key,session_uid,release_uid)
 VALUES(checkpoint,owner_ref,session_id,release_id) ON CONFLICT DO NOTHING;
 IF NOT EXISTS(SELECT FROM paradise_state.runtime_sessions s WHERE s.checkpoint_key=checkpoint
   AND s.owner_key=owner_ref AND s.session_uid=session_id AND s.release_uid=release_id) THEN
   RAISE EXCEPTION 'checkpoint owner binding changed';
 END IF;
 INSERT INTO paradise_state.runtime_checkpoints(checkpoint_key,revision,process_uid)
 VALUES(checkpoint,saved,process_id) ON CONFLICT DO NOTHING;
 IF NOT EXISTS(SELECT FROM paradise_state.runtime_checkpoints c WHERE c.checkpoint_key=checkpoint
   AND c.revision=saved AND c.process_uid=process_id) THEN
   RAISE EXCEPTION 'checkpoint process identity changed';
 END IF;
 RETURN saved;
END $$;

CREATE FUNCTION paradise_state.history_project() RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
 SELECT name FROM paradise_state.project WHERE singleton AND schema_version=1;
$$;

CREATE FUNCTION paradise_state.runtime_history(owner_ref text,sid uuid,after_release uuid,after_revision bigint)
RETURNS TABLE(release_uid uuid,revision bigint,run_uid uuid,recorded_at timestamptz,recovery text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
 SELECT s.release_uid,c.revision,c.request_id,r.recorded_at,
   CASE WHEN r.recorded_at IS NULL THEN 'unrecorded'
        WHEN c.revision=1 THEN 'initial'
        WHEN p.process_uid IS NULL THEN 'continued_unknown_process'
        WHEN p.process_uid=r.process_uid THEN 'continued'
        ELSE 'recovered' END
 FROM paradise_state.runtime_sessions s
 CROSS JOIN LATERAL (
   SELECT pc.revision,pc.request_id FROM paradise_state.checkpoints pc
   WHERE pc.session_id=s.checkpoint_key AND pc.format='paradise.runtime.completed-result' AND pc.format_version=1
     AND (after_release IS NULL OR s.release_uid>after_release OR (s.release_uid=after_release AND pc.revision<after_revision))
   ORDER BY pc.revision DESC LIMIT 51
 ) c
 LEFT JOIN paradise_state.runtime_checkpoints r ON r.checkpoint_key=s.checkpoint_key AND r.revision=c.revision
 LEFT JOIN paradise_state.runtime_checkpoints p ON p.checkpoint_key=s.checkpoint_key AND p.revision=c.revision-1
 WHERE s.owner_key=owner_ref AND s.session_uid=sid
   AND (after_release IS NULL OR s.release_uid>=after_release)
 ORDER BY s.release_uid,c.revision DESC LIMIT 51;
$$;

REVOKE ALL ON FUNCTION paradise_state.append_runtime_checkpoint(text,uuid,bigint,bytea,text,uuid,uuid,uuid),
 paradise_state.history_project(),paradise_state.runtime_history(text,uuid,uuid,bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION paradise_state.append_runtime_checkpoint(text,uuid,bigint,bytea,text,uuid,uuid,uuid) TO :"writer_role";
GRANT CONNECT ON DATABASE :"project_database" TO :"reader_role";
GRANT USAGE ON SCHEMA paradise_state TO :"reader_role";
GRANT EXECUTE ON FUNCTION paradise_state.history_project(),paradise_state.runtime_history(text,uuid,uuid,bigint) TO :"reader_role";
COMMIT;

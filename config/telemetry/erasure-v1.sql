-- Apply to an existing inspection store as the role that installed it.
BEGIN;
SELECT current_database()=:'project_database' AND paradise_routing.project_name()=:'project_name'
  AND has_function_privilege(:'ingress_role','paradise_trace.keep_span(uuid,text,text,text,text,numeric,numeric,text)','EXECUTE') AS scoped \gset
\if :scoped
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected the named project inspection store'; END $$;
\endif

CREATE TABLE paradise_trace.erased_runs (
 run_id uuid PRIMARY KEY REFERENCES paradise_trace.runs ON DELETE CASCADE
);

ALTER FUNCTION paradise_trace.keep_span(uuid,text,text,text,text,numeric,numeric,text) RENAME TO store_observation;
REVOKE ALL ON FUNCTION paradise_trace.store_observation(uuid,text,text,text,text,numeric,numeric,text) FROM :"ingress_role";

CREATE FUNCTION paradise_trace.keep_span(r uuid, who_issued text, who_owns text, sid text, src text,
 started numeric, ended numeric, approved_label text) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 -- Writers share the run lock. An erasure waits for every active writer.
 PERFORM FROM paradise_trace.runs WHERE run_id=r AND issuer=who_issued AND subject=who_owns FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'unavailable trace'; END IF;
 IF EXISTS (SELECT FROM paradise_trace.erased_runs WHERE run_id=r) THEN RETURN false; END IF;
 RETURN paradise_trace.store_observation(r,who_issued,who_owns,sid,src,started,ended,approved_label);
END $$;

CREATE FUNCTION paradise_trace.erase_observations(r uuid) RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 PERFORM FROM paradise_trace.runs WHERE run_id=r FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'unavailable trace'; END IF;
 INSERT INTO paradise_trace.erased_runs VALUES(r) ON CONFLICT DO NOTHING;
 DELETE FROM paradise_trace.observations WHERE run_id=r;
END $$;
REVOKE ALL ON FUNCTION paradise_trace.keep_span(uuid,text,text,text,text,numeric,numeric,text),
 paradise_trace.erase_observations(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION paradise_trace.keep_span(uuid,text,text,text,text,numeric,numeric,text) TO :"ingress_role";
COMMIT;

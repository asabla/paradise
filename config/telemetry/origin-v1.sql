-- Install after runs-v1.sql in the existing project database.
BEGIN;
SELECT (paradise_routing.project_name()=:'project_name' AND current_database()=:'project_database'
 AND has_function_privilege(:'router_role','paradise_trace.record_run(uuid,uuid,uuid,text,uuid,text,text)','EXECUTE')) AS scoped \gset
\if :scoped
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected the project routing login and database'; END $$;
\endif
CREATE FUNCTION paradise_trace.active_pin(a uuid,s uuid)
RETURNS TABLE(release_id uuid,worker_id uuid,pod_id uuid,incarnation text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
 SELECT b.release,w.worker,b.pod_uid,b.container_id FROM paradise_routing.sessions b
 JOIN paradise_routing.workers w USING(agent,release)
 WHERE b.agent=a AND b.session=s AND NOT b.finished AND NOT w.retired AND b.pod_uid IS NOT NULL
$$;
REVOKE ALL ON FUNCTION paradise_trace.active_pin(uuid,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION paradise_trace.active_pin(uuid,uuid) TO :"router_role";
COMMIT;

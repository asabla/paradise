-- Apply as the upstream bootstrap owner in a dedicated Paradise project database.
BEGIN;
SELECT (EXISTS (SELECT FROM paradise_state.project WHERE singleton AND schema_version=1 AND name=:'project_name')
  AND EXISTS (SELECT FROM pg_roles WHERE rolname=:'writer_role' AND NOT rolsuper AND NOT rolcreaterole
              AND NOT rolcreatedb AND NOT rolbypassrls AND NOT pg_has_role(oid,current_user,'MEMBER')
              AND has_table_privilege(oid,'paradise_state.project','SELECT'))
  AND EXISTS (SELECT FROM pg_namespace WHERE nspname='workflow' AND nspowner=current_user::regrole)
  AND EXISTS (SELECT FROM pg_namespace WHERE nspname='workflow_drizzle' AND nspowner=current_user::regrole)
) AS valid_binding \gset
\if :valid_binding
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected the project database, bootstrap owner and separate project writer'; END $$;
\endif
GRANT USAGE ON SCHEMA workflow TO :"writer_role";
GRANT SELECT, INSERT, UPDATE ON workflow.workflow_runs, workflow.workflow_events,
  workflow.workflow_event_slots, workflow.workflow_waits TO :"writer_role";
COMMIT;

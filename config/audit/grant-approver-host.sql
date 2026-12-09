-- Run as the audit migration owner, once per dedicated project host login.
BEGIN;
SELECT EXISTS (
    SELECT FROM pg_roles r WHERE rolname=:'host_role' AND rolcanlogin AND NOT rolsuper
      AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolreplication AND NOT rolbypassrls
      AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member=r.oid)
      AND NOT has_schema_privilege(r.oid,'paradise_audit','CREATE')
      AND NOT has_any_column_privilege(r.oid,'paradise_audit.lifecycle_events','SELECT,INSERT,UPDATE')
      AND NOT has_table_privilege(r.oid,'paradise_audit.lifecycle_events','DELETE,TRUNCATE,TRIGGER')
      AND NOT has_any_column_privilege(r.oid,'paradise_audit.approval_grants','SELECT,INSERT,UPDATE')
      AND NOT has_table_privilege(r.oid,'paradise_audit.approval_grants','DELETE,TRUNCATE')
      AND NOT has_any_column_privilege(r.oid,'paradise_audit.project_events','SELECT')
      AND NOT has_function_privilege(r.oid,'paradise_audit.prune_expired()','EXECUTE')
) AS restricted_host \gset
\if :restricted_host
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected a dedicated project runtime host login'; END $$;
\endif
INSERT INTO paradise_audit.approval_grants(login,project) VALUES (:'host_role',:'project_name');
GRANT USAGE ON SCHEMA paradise_audit TO :"host_role";
GRANT EXECUTE ON FUNCTION paradise_audit.approval_project(), paradise_audit.record_approval(text,text,text,uuid,uuid,uuid,text,text) TO :"host_role";
COMMIT;

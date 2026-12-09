-- Bind one dedicated login to one project as the audit migration owner.
BEGIN;
SELECT (
  EXISTS (SELECT FROM pg_roles WHERE rolname=:'reader_role' AND rolcanlogin AND NOT rolsuper
          AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolreplication AND NOT rolbypassrls)
  AND NOT pg_has_role(:'reader_role',current_user,'MEMBER')
  AND NOT pg_has_role(:'reader_role',:'writer_role','MEMBER')
  AND NOT pg_has_role(:'writer_role',:'reader_role','MEMBER')
  AND NOT EXISTS (SELECT FROM pg_roles r
    WHERE (r.rolname=:'reader_role' OR pg_has_role(:'reader_role',r.oid,'SET') OR pg_has_role(:'reader_role',r.oid,'USAGE'))
      AND (r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolbypassrls
       OR has_schema_privilege(r.oid,'paradise_audit','CREATE')
       OR has_any_column_privilege(r.oid,'paradise_audit.lifecycle_events','SELECT,INSERT,UPDATE')
       OR has_table_privilege(r.oid,'paradise_audit.lifecycle_events','DELETE,TRUNCATE,TRIGGER')
       OR has_any_column_privilege(r.oid,'paradise_audit.read_grants','INSERT,UPDATE')
       OR has_table_privilege(r.oid,'paradise_audit.read_grants','DELETE,TRUNCATE')
       OR has_function_privilege(r.oid,'paradise_audit.prune_expired()','EXECUTE')))
) AS restricted_reader \gset
\if :restricted_reader
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected a separate restricted audit reader'; END $$;
\endif
INSERT INTO paradise_audit.read_grants (login,project) VALUES (:'reader_role',:'project_name');
GRANT USAGE ON SCHEMA paradise_audit TO :"reader_role";
GRANT SELECT ON paradise_audit.project_events TO :"reader_role";
COMMIT;

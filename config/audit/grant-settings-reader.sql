-- Run after settings-v1.sql and grant-reader.sql for this project.
BEGIN;
SELECT EXISTS (SELECT FROM paradise_audit.read_grants
               WHERE login=:'reader_role' AND project=:'project_name') AS bound_reader \gset
\if :bound_reader
GRANT SELECT ON paradise_audit.project_retention TO :"reader_role";
\else
DO $$ BEGIN RAISE EXCEPTION 'provision a reader for this project first'; END $$;
\endif
COMMIT;

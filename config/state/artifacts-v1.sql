-- Install as the checkpoint schema owner after v1.sql in this project database.
BEGIN;
SELECT (EXISTS (SELECT FROM paradise_state.project WHERE name=:'project_name' AND schema_version=1)
        AND current_database()=:'project_database') AS correct_project \gset
\if :correct_project
\else
  DO $$ BEGIN RAISE EXCEPTION 'wrong project or database for artifact binding'; END $$;
\endif
CREATE TABLE paradise_state.artifact_store (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    binding_version integer NOT NULL CHECK (binding_version=1),
    bucket text NOT NULL CHECK (length(bucket) BETWEEN 3 AND 63)
);
INSERT INTO paradise_state.artifact_store (binding_version,bucket) VALUES (1,:'project_bucket');
GRANT SELECT ON paradise_state.artifact_store TO :"writer_role";
COMMIT;

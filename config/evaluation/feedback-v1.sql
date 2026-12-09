-- Apply as the owner of the project's trace-inspection database.
BEGIN;
SELECT current_database()=:'project_database' AND paradise_routing.project_name()=:'project_name'
 AND EXISTS (SELECT FROM pg_roles WHERE rolname=:'feedback_role' AND rolcanlogin AND NOT rolsuper
   AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolreplication AND NOT rolbypassrls)
 AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member=(:'feedback_role')::regrole OR roleid=(:'feedback_role')::regrole)
 AND NOT has_table_privilege(:'feedback_role','paradise_trace.observations','SELECT')
 AND NOT has_function_privilege(:'feedback_role','paradise_trace.capture_labels()','EXECUTE')
 AND NOT has_function_privilege(:'feedback_role','paradise_trace.inspect(uuid,text,text,boolean,uuid,text)','EXECUTE')
 AND NOT has_schema_privilege(:'feedback_role','paradise_state','USAGE')
 AND NOT has_schema_privilege(:'feedback_role','paradise_routing','USAGE') AS scoped \gset
\if :scoped
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected the project inspection database and independent feedback login'; END $$;
\endif
CREATE SCHEMA paradise_feedback;
REVOKE ALL ON SCHEMA paradise_feedback FROM PUBLIC;
CREATE TABLE paradise_feedback.policy (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 version text NOT NULL CHECK (version ~ '^[a-z0-9][a-z0-9._-]{0,62}$'),
 per_mille integer NOT NULL CHECK(per_mille BETWEEN 0 AND 1000),
 latency_ms integer NOT NULL CHECK(latency_ms BETWEEN 1 AND 86400000)
);
CREATE TABLE paradise_feedback.annotations (
 run_id uuid PRIMARY KEY, root_span text NOT NULL, revision bigint NOT NULL CHECK(revision>0),
 consent boolean NOT NULL, allow_regression boolean NOT NULL CHECK (consent OR NOT allow_regression), verdict text, reason text, judge_pass boolean, latency_ms integer, policy_version text,
 CHECK ((consent AND verdict IS NOT NULL AND reason IS NOT NULL AND judge_pass IS NOT NULL AND latency_ms IS NOT NULL AND policy_version IS NOT NULL)
    OR (NOT consent AND verdict IS NULL AND reason IS NULL AND judge_pass IS NULL AND latency_ms IS NULL AND policy_version IS NULL)),
 FOREIGN KEY(run_id,root_span) REFERENCES paradise_trace.observations(run_id,span_id) ON DELETE CASCADE
);

CREATE FUNCTION paradise_feedback.annotate(r uuid, who_issued text, who_owns text, expected bigint,
 opt_in boolean, may_curate boolean, rating text, classification text) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE binding paradise_trace.runs%ROWTYPE; prev paradise_feedback.annotations%ROWTYPE;
 p paradise_feedback.policy%ROWTYPE; observed paradise_trace.observations%ROWTYPE; measured boolean;
BEGIN
 IF expected IS NULL OR expected<0 OR opt_in IS NULL OR may_curate IS NULL OR (may_curate AND NOT opt_in) OR (opt_in AND
   (rating IS NULL OR rating NOT IN ('helpful','unhelpful') OR classification IS NULL OR classification NOT IN ('correctness','latency','usability','other')))
   OR (NOT opt_in AND (rating IS NOT NULL OR classification IS NOT NULL)) THEN RAISE EXCEPTION 'invalid annotation'; END IF;
 SELECT * INTO binding FROM paradise_trace.runs WHERE run_id=r AND issuer=who_issued AND subject=who_owns FOR UPDATE;
 IF NOT FOUND THEN RETURN '{"result":"missing"}'; END IF;
 SELECT * INTO prev FROM paradise_feedback.annotations WHERE run_id=r;
 IF NOT opt_in AND (prev.run_id IS NULL OR NOT prev.consent) THEN
   RETURN jsonb_build_object('result','withdrawn','revision',coalesce(prev.revision,0));
 END IF;
 IF coalesce(prev.revision,0)<>expected THEN RETURN jsonb_build_object('result','conflict','revision',coalesce(prev.revision,0)); END IF;
 IF NOT opt_in THEN
   UPDATE paradise_feedback.annotations SET revision=revision+1,consent=false,allow_regression=false,verdict=NULL,reason=NULL,
      judge_pass=NULL,latency_ms=NULL,policy_version=NULL WHERE run_id=r;
   RETURN jsonb_build_object('result','withdrawn','revision',expected+1);
 END IF;
 SELECT * INTO observed FROM paradise_trace.observations o WHERE o.run_id=r AND span_id=binding.root_span
   AND o.recorded_at>statement_timestamp()-make_interval(secs=>(SELECT span_seconds FROM paradise_trace.inspection_policy WHERE singleton)) FOR SHARE;
 IF NOT FOUND THEN RETURN '{"result":"unsampled"}'; END IF;
 SELECT * INTO p FROM paradise_feedback.policy WHERE singleton FOR SHARE;
 IF NOT FOUND OR (('x'||substr(replace(r::text,'-',''),1,8))::bit(32)::bigint % 1000)>=p.per_mille THEN
   RETURN '{"result":"unsampled"}'; END IF;
 measured:=observed.end_ns-observed.start_ns <= p.latency_ms::numeric*1000000;
 INSERT INTO paradise_feedback.annotations VALUES(r,binding.root_span,expected+1,true,may_curate,rating,classification,measured,p.latency_ms,p.version)
  ON CONFLICT(run_id) DO UPDATE SET revision=excluded.revision,consent=true,allow_regression=excluded.allow_regression,verdict=excluded.verdict,reason=excluded.reason,
   judge_pass=excluded.judge_pass,latency_ms=excluded.latency_ms,policy_version=excluded.policy_version;
 RETURN jsonb_build_object('result','recorded','revision',expected+1,'trace',binding.trace_id,'release',binding.release_id,
     'judge','duration-v1','passed',measured,'thresholdMs',p.latency_ms,'policy',p.version);
END $$;

REVOKE ALL ON FUNCTION paradise_feedback.annotate(uuid,text,text,bigint,boolean,boolean,text,text) FROM PUBLIC;
GRANT CONNECT ON DATABASE :"project_database" TO :"feedback_role";
GRANT USAGE ON SCHEMA paradise_routing,paradise_feedback TO :"feedback_role";
GRANT EXECUTE ON FUNCTION paradise_routing.project_name(),paradise_feedback.annotate(uuid,text,text,bigint,boolean,boolean,text,text) TO :"feedback_role";
-- The curator is the project database owner. Only reviewed synthetic case bytes
-- enter a dataset, independently of the runtime input, output and annotations.
CREATE TABLE paradise_feedback.case_library (
 id text PRIMARY KEY CHECK (id ~ '^[a-z][a-z0-9-]{0,62}$'),
 reason text NOT NULL CHECK (reason IN ('correctness','latency','usability','other')),
 input jsonb NOT NULL CHECK(input<>'null'::jsonb AND octet_length(input::text)<=32768),
 expected jsonb NOT NULL CHECK(expected<>'null'::jsonb AND octet_length(expected::text)<=32768)
);
CREATE FUNCTION paradise_feedback.curate(r uuid, reviewed_revision bigint, case_id text, dataset_version text)
RETURNS jsonb LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE choice paradise_feedback.case_library%ROWTYPE;
BEGIN
 IF dataset_version IS NULL OR dataset_version !~ '^[a-z0-9][a-z0-9._-]{0,62}$' THEN RAISE EXCEPTION 'invalid dataset version'; END IF;
 SELECT c.* INTO STRICT choice FROM paradise_feedback.annotations a
 JOIN paradise_trace.observations o ON (o.run_id,o.span_id)=(a.run_id,a.root_span)
 JOIN paradise_feedback.case_library c ON c.reason=a.reason AND c.id=case_id
 WHERE a.run_id=r AND a.revision=reviewed_revision AND a.allow_regression AND a.consent
   AND o.recorded_at>statement_timestamp()-make_interval(secs=>(SELECT span_seconds FROM paradise_trace.inspection_policy WHERE singleton))
 FOR SHARE OF a,o,c;
 RETURN jsonb_build_object('version',dataset_version,'cases',jsonb_build_array(jsonb_build_object(
   'id',choice.id,'input',choice.input,'expected',choice.expected)));
END $$;
REVOKE ALL ON FUNCTION paradise_feedback.curate(uuid,bigint,text,text) FROM PUBLIC;
COMMIT;

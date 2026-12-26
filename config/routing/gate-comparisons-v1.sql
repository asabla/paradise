-- Add content-free case evidence after gates-v1.sql and promotion-portal-v1.sql.
BEGIN;
SELECT current_database()=:'project_database' AND paradise_routing.project_name()=:'project_name'
 AND :'evaluator_role' <> :'promotion_role'
 AND has_function_privilege(:'evaluator_role',
   'paradise_gate.record(uuid,uuid,uuid,bigint,text,text,text,text,text,uuid,uuid,text,text)','EXECUTE')
 AND has_function_privilege(:'promotion_role','paradise_gate.promotion_options(uuid)','EXECUTE') AS scoped \gset
\if :scoped
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected the project evaluator and promotion logins'; END $$;
\endif

CREATE TABLE paradise_gate.comparisons (
 decision uuid PRIMARY KEY REFERENCES paradise_gate.decisions,
 cases jsonb NOT NULL
);
REVOKE ALL ON paradise_gate.comparisons FROM PUBLIC;

CREATE FUNCTION paradise_gate.record_with_comparison(a uuid,r uuid,w uuid,expected bigint,policy_hash text,img text,proof text,
 cand text,base text,cjob uuid,bjob uuid,outcome text,why text,case_results jsonb) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE d uuid;
BEGIN
 IF jsonb_typeof(case_results) IS DISTINCT FROM 'array' OR octet_length(case_results::text)>512000 THEN
   RAISE EXCEPTION 'invalid case comparison evidence';
 END IF;
 IF jsonb_array_length(case_results)>1000 OR
   (jsonb_array_length(case_results)=0) IS DISTINCT FROM (why IN ('incomplete_execution','incompatible_baseline')) OR
   EXISTS (SELECT FROM jsonb_array_elements(case_results) c(row)
     WHERE CASE WHEN jsonb_typeof(row)<>'object' THEN true ELSE
       (SELECT count(*) FROM jsonb_object_keys(row))<>6
       OR jsonb_typeof(row->'case') IS DISTINCT FROM 'string'
       OR coalesce(row->>'case','') !~ '^([A-Za-z0-9][A-Za-z0-9._/-]{0,127}|Case [1-9][0-9]{0,3})$'
       OR coalesce(row->>'expected','') !~ '^sha256:[0-9a-f]{64}$'
       OR coalesce(row->>'candidateOutput','') !~ '^sha256:[0-9a-f]{64}$'
       OR coalesce(row->>'baselineOutput','') !~ '^sha256:[0-9a-f]{64}$'
       OR jsonb_typeof(row->'candidatePassed') IS DISTINCT FROM 'boolean'
       OR jsonb_typeof(row->'baselinePassed') IS DISTINCT FROM 'boolean' END) THEN
   RAISE EXCEPTION 'invalid case comparison evidence';
 END IF;
 d := paradise_gate.record(a,r,w,expected,policy_hash,img,proof,cand,base,cjob,bjob,outcome,why);
 INSERT INTO paradise_gate.comparisons(decision,cases) VALUES(d,case_results) ON CONFLICT DO NOTHING;
 IF NOT EXISTS(SELECT FROM paradise_gate.comparisons WHERE decision=d AND cases=case_results) THEN
   RAISE EXCEPTION 'different comparison already recorded for decision';
 END IF;
 RETURN d;
END $$;

CREATE FUNCTION paradise_gate.candidate_comparison(a uuid,d uuid) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
 SELECT c.cases FROM paradise_gate.comparisons c
 WHERE c.decision=d AND EXISTS (
   SELECT FROM jsonb_array_elements(paradise_gate.promotion_options(a)->'options') x
   WHERE x->>'decision'=d::text);
$$;
REVOKE ALL ON FUNCTION paradise_gate.record_with_comparison(uuid,uuid,uuid,bigint,text,text,text,text,text,uuid,uuid,text,text,jsonb),
 paradise_gate.candidate_comparison(uuid,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION paradise_gate.record_with_comparison(uuid,uuid,uuid,bigint,text,text,text,text,text,uuid,uuid,text,text,jsonb) TO :"evaluator_role";
GRANT EXECUTE ON FUNCTION paradise_gate.candidate_comparison(uuid,uuid) TO :"promotion_role";
COMMIT;

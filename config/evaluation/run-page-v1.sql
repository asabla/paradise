-- Install as the owner of the project's trace and evaluation schemas.
BEGIN;
SELECT current_database()=:'project_database' AND paradise_routing.project_name()=:'project_name'
 AND has_function_privilege(:'reader_role','paradise_trace.inspect(uuid,text,text,boolean,uuid,text)','EXECUTE')
 AND NOT has_table_privilege(:'reader_role','paradise_feedback.annotations','SELECT')
 AS valid_reader \gset
\if :valid_reader
\else
 \echo 'expected a project trace reader'
 \quit 3
\endif
CREATE FUNCTION paradise_feedback.run_page(r uuid, issued text, owner_id text, allowed boolean, request uuid, cursor_id text)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE page jsonb; quality jsonb;
BEGIN
 page:=paradise_trace.inspect(r,issued,owner_id,allowed,request,cursor_id);
 IF page->>'result'<>'read' THEN RETURN page; END IF;
 SELECT jsonb_build_object('verdict',a.verdict,'reason',a.reason,'revision',a.revision,'baseline',a.policy_version,
   'judge','duration-v1','passed',a.judge_pass,'thresholdMs',a.latency_ms) INTO quality
 FROM paradise_feedback.annotations a
 JOIN paradise_trace.observations o ON o.run_id=a.run_id AND o.span_id=a.root_span
 CROSS JOIN paradise_trace.inspection_policy p
 WHERE a.run_id=r AND a.consent AND o.source='runtime' AND p.singleton
   AND o.recorded_at>statement_timestamp()-make_interval(secs=>p.span_seconds);
 RETURN page||jsonb_build_object('evaluation',quality);
END $$;
REVOKE ALL ON FUNCTION paradise_feedback.run_page(uuid,text,text,boolean,uuid,text) FROM PUBLIC;
GRANT USAGE ON SCHEMA paradise_feedback TO :"reader_role";
GRANT EXECUTE ON FUNCTION paradise_feedback.run_page(uuid,text,text,boolean,uuid,text) TO :"reader_role";
COMMIT;

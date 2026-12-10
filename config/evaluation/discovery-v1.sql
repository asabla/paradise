-- Apply after run-page-v1.sql as the project database owner.
BEGIN;
SELECT current_database()=:'project_database' AND paradise_routing.project_name()=:'project_name'
 AND has_function_privilege(:'reader_role','paradise_feedback.run_page(uuid,text,text,boolean,uuid,text)','EXECUTE')
 AND NOT has_table_privilege(:'reader_role','paradise_trace.runs','SELECT')
 AND NOT has_table_privilege(:'reader_role','paradise_trace.observations','SELECT')
 AS scoped \gset
\if :scoped
\else
 \echo 'expected the restricted project trace reader'
 \quit 3
\endif

-- Subject is length-bounded; do not index the potentially long issuer.
-- The query still matches both exact verified identity fields.
CREATE INDEX runs_owner ON paradise_trace.runs(subject,run_id);
CREATE TABLE paradise_trace.directory_reads (
 request_id uuid PRIMARY KEY, actor_issuer text NOT NULL, actor_subject text NOT NULL,
 directory text NOT NULL CHECK(directory IN ('runs','sessions')), agent_filter uuid,
 result text NOT NULL CHECK(result IN ('read','denied')),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX directory_reads_expire ON paradise_trace.directory_reads(recorded_at);
REVOKE ALL ON paradise_trace.directory_reads FROM PUBLIC;

-- Only records with a currently retained observation are discoverable. This
-- does not expose payloads, other owners, undelivered runs or session status.
-- The page uses a bounded keyset, not an offset into an unbounded result.
CREATE FUNCTION paradise_trace.discover(who_issued text, who_owns text, permitted boolean, request uuid,
 directory_kind text, before_seen timestamptz, before_run uuid, agent_filter uuid)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE p paradise_trace.inspection_policy%ROWTYPE; outcome text; items jsonb;
BEGIN
 SELECT * INTO STRICT p FROM paradise_trace.inspection_policy WHERE singleton;
 IF NOT coalesce(length(who_issued) BETWEEN 1 AND 2048 AND length(who_owns) BETWEEN 1 AND 255
   AND directory_kind IN ('runs','sessions'),false)
   OR (before_seen IS NULL) <> (before_run IS NULL) THEN
   RAISE EXCEPTION 'invalid retained directory request';
 END IF;
 outcome:=CASE WHEN permitted IS TRUE THEN 'read' ELSE 'denied' END;
 INSERT INTO paradise_trace.directory_reads(request_id,actor_issuer,actor_subject,directory,result,agent_filter)
 VALUES(request,who_issued,who_owns,directory_kind,outcome,agent_filter);
 IF outcome<>'read' THEN RETURN jsonb_build_object('result',outcome); END IF;
 WITH retained AS MATERIALIZED (
   SELECT b.run_id,b.agent,b.session_id,b.release_id,o.last_seen,o.root_duration
   FROM paradise_trace.runs b
   CROSS JOIN LATERAL (
     SELECT max(s.recorded_at) AS last_seen, max(s.end_ns-s.start_ns) FILTER(WHERE s.source='runtime' AND s.span_id=b.root_span) AS root_duration
     FROM paradise_trace.observations s
     WHERE s.run_id=b.run_id AND s.recorded_at>statement_timestamp()-make_interval(secs=>p.span_seconds)
   ) o
   WHERE b.issuer=who_issued AND b.subject=who_owns AND (agent_filter IS NULL OR b.agent=agent_filter) AND o.last_seen IS NOT NULL
 ), chosen AS (
   SELECT * FROM retained WHERE directory_kind='runs'
   UNION ALL
   SELECT * FROM (
     SELECT DISTINCT ON (agent,session_id) * FROM retained
     ORDER BY agent,session_id,last_seen DESC,run_id DESC
   ) sessions WHERE directory_kind='sessions'
 ), page AS (
   SELECT * FROM chosen
   WHERE before_seen IS NULL OR (last_seen,run_id)<(before_seen,before_run)
   ORDER BY last_seen DESC,run_id DESC LIMIT 26
 )
 SELECT coalesce(jsonb_agg(jsonb_build_object('runID',run_id,'agentUID',agent,
   'sessionID',session_id,'releaseUID',release_id,'lastSeen',last_seen,'rootDurationNS',root_duration::text)
   ORDER BY last_seen DESC,run_id DESC),'[]'::jsonb) INTO items FROM page;
 RETURN jsonb_build_object('result','read','items',items);
END $$;
REVOKE ALL ON FUNCTION paradise_trace.discover(text,text,boolean,uuid,text,timestamptz,uuid,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION paradise_trace.discover(text,text,boolean,uuid,text,timestamptz,uuid,uuid) TO :"reader_role";

-- Preserve the existing policy-controlled expiry path and add directory audit
-- events to that same retention window.
CREATE OR REPLACE FUNCTION paradise_trace.expire_inspections() RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE p paradise_trace.inspection_policy%ROWTYPE;
BEGIN
 SELECT * INTO STRICT p FROM paradise_trace.inspection_policy WHERE singleton;
 DELETE FROM paradise_trace.observations WHERE recorded_at<=statement_timestamp()-make_interval(secs=>p.span_seconds);
 DELETE FROM paradise_trace.inspections WHERE recorded_at<=statement_timestamp()-make_interval(secs=>p.audit_seconds);
 DELETE FROM paradise_trace.directory_reads WHERE recorded_at<=statement_timestamp()-make_interval(secs=>p.audit_seconds);
END $$;
REVOKE ALL ON FUNCTION paradise_trace.expire_inspections() FROM PUBLIC;
COMMIT;

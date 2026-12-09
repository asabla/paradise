-- Install after runs-v1.sql in one project database as its migration owner.
BEGIN;
SELECT (current_database()=:'project_database' AND paradise_routing.project_name()=:'project_name'
  AND has_function_privilege(:'ingress_role','paradise_trace.lookup_run(uuid,text,text)','EXECUTE')
  AND EXISTS (SELECT FROM pg_roles WHERE rolname=:'reader_role' AND rolcanlogin AND NOT rolsuper
      AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolreplication AND NOT rolbypassrls)
  AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member=(:'reader_role')::regrole)
  AND NOT pg_has_role(:'writer_role',:'reader_role','MEMBER')
  AND NOT pg_has_role(:'ingress_role',:'reader_role','MEMBER')
  AND NOT pg_has_role(:'router_role',:'reader_role','MEMBER')) AS scoped \gset
\if :scoped
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected a separate trace reader login and project database'; END $$;
\endif

CREATE TABLE paradise_trace.inspection_policy (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 span_seconds integer NOT NULL CHECK (span_seconds>0),
 audit_seconds integer NOT NULL CHECK (audit_seconds>0),
 spans_per_minute integer NOT NULL CHECK (spans_per_minute BETWEEN 0 AND 100000),
 capture_labels text[] NOT NULL DEFAULT '{}' CHECK (array_position(capture_labels,NULL) IS NULL
   AND cardinality(capture_labels)<=64 AND coalesce(array_to_string(capture_labels,','),'') ~ '^([a-z][a-z0-9_-]{0,31}(,[a-z][a-z0-9_-]{0,31})*)?$')
);
CREATE TABLE paradise_trace.observations (
 run_id uuid NOT NULL REFERENCES paradise_trace.runs,
 span_id text NOT NULL CHECK (span_id ~ '^[0-9a-f]{16}$'),
 source text NOT NULL CHECK (source IN ('runtime','inference','sandbox')),
 start_ns numeric(20,0) NOT NULL CHECK (start_ns>0),
 end_ns numeric(20,0) NOT NULL CHECK (end_ns>=start_ns),
 label text,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(run_id,span_id)
);
CREATE INDEX observations_expire ON paradise_trace.observations(recorded_at);
CREATE TABLE paradise_trace.sample_budget (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 minute timestamptz NOT NULL, used integer NOT NULL CHECK(used>0)
);
CREATE TABLE paradise_trace.inspections (
 request_id uuid PRIMARY KEY, actor_issuer text NOT NULL, actor_subject text NOT NULL, run_id uuid NOT NULL,
 result text NOT NULL CHECK(result IN ('read','denied','missing')),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX inspections_expire ON paradise_trace.inspections(recorded_at);

CREATE FUNCTION paradise_trace.capture_labels() RETURNS text[]
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE labels text[];
BEGIN
 SELECT p.capture_labels INTO STRICT labels FROM paradise_trace.inspection_policy p WHERE singleton;
 RETURN labels;
END $$;

CREATE FUNCTION paradise_trace.keep_span(r uuid, who_issued text, who_owns text, sid text, src text,
 started numeric, ended numeric, approved_label text) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE p paradise_trace.inspection_policy%ROWTYPE; original paradise_trace.observations%ROWTYPE;
 binding paradise_trace.runs%ROWTYPE; window_start timestamptz;
BEGIN
 SELECT * INTO STRICT binding FROM paradise_trace.runs WHERE run_id=r AND issuer=who_issued AND subject=who_owns;
 IF (src='runtime') IS DISTINCT FROM (sid=binding.root_span) THEN RAISE EXCEPTION 'span conflicts with binding'; END IF;
 -- Serialize budget consumption, duplicates and policy changes in this project.
 SELECT * INTO STRICT p FROM paradise_trace.inspection_policy WHERE singleton FOR UPDATE;
 IF NOT (approved_label=ANY(p.capture_labels)) THEN approved_label:=NULL; END IF;
 SELECT * INTO original FROM paradise_trace.observations WHERE run_id=r AND span_id=sid;
 IF FOUND THEN
   IF (original.source,original.start_ns,original.end_ns) IS DISTINCT FROM (src,started,ended)
      THEN RAISE EXCEPTION 'span was reused with a different interval'; END IF;
   RETURN original.recorded_at > clock_timestamp()-make_interval(secs=>p.span_seconds);
 END IF;
 IF p.spans_per_minute=0 THEN RETURN false; END IF;
 window_start:=date_trunc('minute',clock_timestamp());
 INSERT INTO paradise_trace.sample_budget AS b(minute,used) VALUES(window_start,1)
  ON CONFLICT(singleton) DO UPDATE SET minute=excluded.minute,used=CASE WHEN b.minute=excluded.minute THEN b.used+1 ELSE 1 END
  WHERE b.minute<excluded.minute OR (b.minute=excluded.minute AND b.used<p.spans_per_minute);
 IF NOT FOUND THEN RETURN false; END IF;
 INSERT INTO paradise_trace.observations(run_id,span_id,source,start_ns,end_ns,label) VALUES(r,sid,src,started,ended,approved_label);
 RETURN true;
END $$;

CREATE FUNCTION paradise_trace.inspect(r uuid, who_issued text, who_owns text, permitted boolean, request uuid, after_id text)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE p paradise_trace.inspection_policy%ROWTYPE; binding paradise_trace.runs%ROWTYPE; outcome text; spans jsonb;
BEGIN
 SELECT * INTO STRICT p FROM paradise_trace.inspection_policy WHERE singleton;
 IF NOT coalesce(length(who_issued) BETWEEN 1 AND 2048 AND length(who_owns) BETWEEN 1 AND 255,false)
    OR after_id IS NULL OR (after_id<>'' AND after_id !~ '^[0-9a-f]{16}$') THEN RAISE EXCEPTION 'invalid trace request'; END IF;
 IF permitted IS TRUE THEN
   SELECT * INTO binding FROM paradise_trace.runs WHERE run_id=r AND issuer=who_issued AND subject=who_owns;
   outcome:=CASE WHEN FOUND THEN 'read' ELSE 'missing' END;
 ELSE outcome:='denied'; END IF;
 INSERT INTO paradise_trace.inspections(request_id,actor_issuer,actor_subject,run_id,result) VALUES(request,who_issued,who_owns,r,outcome);
 IF outcome<>'read' THEN RETURN jsonb_build_object('result',outcome); END IF;
 SELECT coalesce(jsonb_agg(x.row ORDER BY x.id),'[]'::jsonb) INTO spans FROM (
   SELECT o.span_id AS id,jsonb_strip_nulls(jsonb_build_object('spanId',o.span_id,'source',o.source,
     'startTimeUnixNano',o.start_ns::text,'endTimeUnixNano',o.end_ns::text,
     'category',CASE WHEN o.label=ANY(p.capture_labels) THEN o.label END)) AS row
   FROM paradise_trace.observations o WHERE o.run_id=r AND o.span_id>after_id
     AND o.recorded_at>statement_timestamp()-make_interval(secs=>p.span_seconds) ORDER BY o.span_id LIMIT 100
 ) x;
 RETURN jsonb_build_object('result','read','traceId',replace(binding.trace_id::text,'-',''),'rootSpanId',binding.root_span,
   'agentUID',binding.agent,'releaseUID',binding.release_id,'sessionID',binding.session_id,'runID',r,'observations',spans);
END $$;

CREATE FUNCTION paradise_trace.expire_inspections() RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE p paradise_trace.inspection_policy%ROWTYPE;
BEGIN
 SELECT * INTO STRICT p FROM paradise_trace.inspection_policy WHERE singleton;
 DELETE FROM paradise_trace.observations WHERE recorded_at<=statement_timestamp()-make_interval(secs=>p.span_seconds);
 DELETE FROM paradise_trace.inspections WHERE recorded_at<=statement_timestamp()-make_interval(secs=>p.audit_seconds);
END $$;
REVOKE ALL ON FUNCTION paradise_trace.capture_labels(),paradise_trace.keep_span(uuid,text,text,text,text,numeric,numeric,text),
 paradise_trace.inspect(uuid,text,text,boolean,uuid,text),paradise_trace.expire_inspections() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION paradise_trace.capture_labels(),paradise_trace.keep_span(uuid,text,text,text,text,numeric,numeric,text) TO :"ingress_role";
GRANT USAGE ON SCHEMA paradise_routing TO :"ingress_role";
GRANT EXECUTE ON FUNCTION paradise_routing.project_name() TO :"ingress_role";
GRANT CONNECT ON DATABASE :"project_database" TO :"reader_role";
GRANT USAGE ON SCHEMA paradise_trace,paradise_routing TO :"reader_role";
GRANT EXECUTE ON FUNCTION paradise_routing.project_name(),paradise_trace.inspect(uuid,text,text,boolean,uuid,text) TO :"reader_role";
COMMIT;

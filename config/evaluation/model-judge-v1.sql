-- Install after feedback-v1.sql as the project database owner.
BEGIN;
CREATE TABLE paradise_feedback.judge_policy (
    singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
    model text NOT NULL CHECK(model ~ '^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$'),
    weights text NOT NULL CHECK(weights ~ '^sha256:[a-f0-9]{64}$')
);
CREATE TABLE paradise_feedback.judgments (
    run_id uuid PRIMARY KEY REFERENCES paradise_feedback.annotations ON DELETE CASCADE,
    revision bigint NOT NULL, model text NOT NULL, weights text NOT NULL,
    attempt uuid NOT NULL, started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    verdict text CHECK(verdict IN ('ok','review','unknown'))
);
CREATE FUNCTION paradise_feedback.clear_judgment() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
SET search_path=pg_catalog,pg_temp AS $$ BEGIN
    DELETE FROM paradise_feedback.judgments WHERE run_id=OLD.run_id;
    RETURN NEW;
END $$;
CREATE TRIGGER clear_prior_judge BEFORE UPDATE ON paradise_feedback.annotations
FOR EACH ROW EXECUTE FUNCTION paradise_feedback.clear_judgment();

-- A caller consents to a particular revision. Recheck ownership, source span,
-- retention and the current project policy before reserving and before publishing.
CREATE FUNCTION paradise_feedback.judge(r uuid,i text,s text,rev bigint,m text,w text,ticket uuid,answer text)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE a paradise_feedback.annotations%ROWTYPE; b paradise_trace.runs%ROWTYPE;
 prior paradise_feedback.judgments%ROWTYPE; receipt jsonb;
BEGIN
 SELECT * INTO b FROM paradise_trace.runs WHERE run_id=r AND issuer=i AND subject=s FOR UPDATE;
 IF NOT FOUND THEN RETURN '{"result":"missing"}'; END IF;
 SELECT f.* INTO a FROM paradise_feedback.annotations f JOIN paradise_trace.observations o
   ON (o.run_id,o.span_id)=(f.run_id,f.root_span) WHERE f.run_id=r AND f.consent
   AND o.recorded_at>statement_timestamp()-make_interval(secs=>(SELECT span_seconds FROM paradise_trace.inspection_policy WHERE singleton)) FOR SHARE OF f,o;
 IF NOT FOUND THEN RETURN '{"result":"missing"}'; END IF;
 IF a.revision<>rev THEN RETURN '{"result":"changed"}'; END IF;
 PERFORM 1 FROM paradise_feedback.judge_policy WHERE model=m AND weights=w FOR SHARE;
 IF NOT FOUND THEN RETURN '{"result":"disabled"}'; END IF;
 receipt:=jsonb_build_object('trace',b.trace_id,'release',b.release_id,'revision',rev,'model',m,'weights',w,'rubric','feedback-triage-v1');
 SELECT * INTO prior FROM paradise_feedback.judgments WHERE run_id=r;
 IF FOUND AND prior.model=m AND prior.weights=w AND prior.verdict IS NOT NULL THEN
   RETURN receipt||jsonb_build_object('result','recorded','verdict',prior.verdict);
 END IF;
 IF answer IS NOT NULL THEN
   IF answer NOT IN ('ok','review','unknown') OR prior.attempt IS DISTINCT FROM ticket
      OR prior.model<>m OR prior.weights<>w THEN RETURN '{"result":"changed"}'; END IF;
   UPDATE paradise_feedback.judgments SET verdict=answer WHERE run_id=r;
   RETURN receipt||jsonb_build_object('result','recorded','verdict',answer);
 END IF;
 IF prior.started_at>clock_timestamp()-interval '2 minutes' AND prior.verdict IS NULL THEN RETURN '{"result":"busy"}'; END IF;
 INSERT INTO paradise_feedback.judgments(run_id,revision,model,weights,attempt) VALUES(r,rev,m,w,ticket)
 ON CONFLICT(run_id) DO UPDATE SET revision=rev,model=m,weights=w,attempt=ticket,started_at=clock_timestamp(),verdict=NULL;
 RETURN jsonb_build_object('result','reserved','rating',a.verdict,'reason',a.reason,'latencyPassed',a.judge_pass);
END $$;
REVOKE ALL ON ALL TABLES IN SCHEMA paradise_feedback FROM PUBLIC;
REVOKE ALL ON FUNCTION paradise_feedback.clear_judgment(),paradise_feedback.judge(uuid,text,text,bigint,text,text,uuid,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION paradise_feedback.judge(uuid,text,text,bigint,text,text,uuid,text) TO :"feedback_role";
COMMIT;

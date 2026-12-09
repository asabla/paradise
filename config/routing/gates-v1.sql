-- Install as the project database owner after instances-v1.sql. Each login is site-managed.
BEGIN;
SELECT (current_database()=:'project_database' AND paradise_routing.project_name()=:'project_name'
 AND has_function_privilege(:'operator_role','paradise_routing.promote(uuid,uuid,uuid,bigint)','EXECUTE')
 AND (SELECT count(*)=5 FROM pg_roles WHERE rolname IN
    (:'writer_role',:'operator_role',:'router_role',:'evaluator_role',:'review_role'))
 AND (SELECT count(*)=2 FROM pg_roles r WHERE rolname IN (:'evaluator_role',:'review_role')
    AND rolcanlogin AND NOT rolsuper AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolreplication AND NOT rolbypassrls
    AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member=r.oid)
    AND NOT has_schema_privilege(r.oid,'paradise_routing','CREATE')
    AND NOT has_any_column_privilege(r.oid,'paradise_routing.agents','INSERT,UPDATE'))
 AND NOT EXISTS (SELECT FROM pg_auth_members m JOIN pg_roles r ON r.oid=m.roleid WHERE r.rolname IN (:'evaluator_role',:'review_role')))
 AS scoped \gset
\if :scoped
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected the project database and separate restricted gate roles'; END $$;
\endif
CREATE SCHEMA paradise_gate;
REVOKE ALL ON SCHEMA paradise_gate FROM PUBLIC;
CREATE DOMAIN paradise_gate.digest AS text CHECK (VALUE ~ '^sha256:[0-9a-f]{64}$');
CREATE TABLE paradise_gate.policy (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 epoch uuid NOT NULL UNIQUE,
 digest paradise_gate.digest NOT NULL
);
-- A new epoch invalidates decisions after every policy change, including rotation back to earlier bytes.
CREATE FUNCTION paradise_gate.set_policy(hash paradise_gate.digest) RETURNS void
LANGUAGE sql SET search_path=pg_catalog,pg_temp AS $$
 INSERT INTO paradise_gate.policy(epoch,digest) VALUES(gen_random_uuid(),hash)
 ON CONFLICT(singleton) DO UPDATE SET epoch=excluded.epoch,digest=excluded.digest
$$;
CREATE TABLE paradise_gate.reviewers (
 issuer text NOT NULL, subject text NOT NULL, may_override boolean NOT NULL,
 PRIMARY KEY(issuer,subject)
);
CREATE TABLE paradise_gate.decisions (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 writer name NOT NULL DEFAULT session_user, agent uuid NOT NULL, release uuid NOT NULL, worker uuid NOT NULL,
 revision bigint NOT NULL CHECK(revision>=0), epoch uuid NOT NULL, policy paradise_gate.digest NOT NULL,
 image text NOT NULL CHECK (image ~ '@sha256:[0-9a-f]{64}$'), provenance paradise_gate.digest NOT NULL,
 candidate_evidence paradise_gate.digest NOT NULL, baseline_evidence paradise_gate.digest NOT NULL,
 candidate_job uuid NOT NULL, baseline_job uuid NOT NULL CHECK(baseline_job<>candidate_job),
 state text NOT NULL CHECK(state IN ('blocked','review_required','override_required','eligible')),
 reason text NOT NULL CHECK(reason IN ('incomplete_execution','incompatible_baseline','critical_case_missing','critical_case_failed','below_hard_minimum','baseline_regression','policy_requires_review','criteria_met')),
 UNIQUE(agent,release,worker,revision,epoch,candidate_evidence,baseline_evidence),
 FOREIGN KEY (agent,release) REFERENCES paradise_routing.workers(agent,release)
);
CREATE TABLE paradise_gate.reviews (
 decision uuid PRIMARY KEY REFERENCES paradise_gate.decisions,
 reviewed_at timestamptz NOT NULL DEFAULT clock_timestamp(), issuer text NOT NULL, subject text NOT NULL,
 action text NOT NULL CHECK(action IN ('approve','override','reject')),
 reference text NOT NULL CHECK(reference ~ '^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$')
);
CREATE TABLE paradise_gate.promotions (
 decision uuid PRIMARY KEY REFERENCES paradise_gate.decisions, promoted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 operator_login name NOT NULL DEFAULT session_user, routing_revision bigint NOT NULL
);
CREATE FUNCTION paradise_gate.record(a uuid,r uuid,w uuid,expected bigint,policy_hash text,img text,proof text,
 cand text,base text,cjob uuid,bjob uuid,outcome text,why text) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE version uuid; decision uuid;
BEGIN
 SELECT epoch INTO STRICT version FROM paradise_gate.policy WHERE singleton AND digest=policy_hash FOR SHARE;
 PERFORM FROM paradise_routing.agents WHERE agent=a AND revision=expected FOR SHARE;
 IF NOT FOUND OR NOT EXISTS(SELECT FROM paradise_routing.workers WHERE agent=a AND release=r AND worker=w AND NOT retired)
 THEN RAISE EXCEPTION 'release or revision unavailable'; END IF;
 IF (outcome='eligible') IS DISTINCT FROM (why='criteria_met') OR
    (outcome='review_required') IS DISTINCT FROM (why='policy_requires_review') OR
    (outcome='override_required') IS DISTINCT FROM (why='baseline_regression') THEN
   RAISE EXCEPTION 'inconsistent gate decision';
 END IF;
 INSERT INTO paradise_gate.decisions(agent,release,worker,revision,epoch,policy,image,provenance,candidate_evidence,
        baseline_evidence,candidate_job,baseline_job,state,reason)
 VALUES(a,r,w,expected,version,policy_hash,img,proof,cand,base,cjob,bjob,outcome,why) ON CONFLICT DO NOTHING RETURNING id INTO decision;
 IF decision IS NULL THEN
   SELECT id INTO STRICT decision FROM paradise_gate.decisions WHERE agent=a AND release=r AND worker=w AND revision=expected
    AND epoch=version AND candidate_evidence=cand AND baseline_evidence=base AND image=img AND provenance=proof
    AND candidate_job=cjob AND baseline_job=bjob AND state=outcome AND reason=why;
 END IF;
 RETURN decision;
END $$;
CREATE FUNCTION paradise_gate.review(d uuid,who_issued text,who text,act text,ref text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE gate paradise_gate.decisions%ROWTYPE; old paradise_gate.reviews%ROWTYPE; can_override boolean;
BEGIN
 SELECT * INTO STRICT gate FROM paradise_gate.decisions WHERE id=d FOR UPDATE;
 SELECT may_override INTO STRICT can_override FROM paradise_gate.reviewers WHERE issuer=who_issued AND subject=who FOR SHARE;
 PERFORM FROM paradise_gate.policy WHERE singleton AND epoch=gate.epoch FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'policy changed'; END IF;
 IF NOT ((act='approve' AND gate.state='review_required') OR (act='override' AND can_override AND gate.state='override_required')
  OR (act='reject' AND gate.state IN ('review_required','override_required'))) THEN RAISE EXCEPTION 'review cannot authorize this outcome'; END IF;
 SELECT * INTO old FROM paradise_gate.reviews WHERE decision=d;
 IF FOUND THEN
   IF (old.issuer,old.subject,old.action,old.reference) IS DISTINCT FROM (who_issued,who,act,ref) THEN RAISE EXCEPTION 'decision already reviewed'; END IF;
   RETURN;
 END IF;
 INSERT INTO paradise_gate.reviews(decision,issuer,subject,action,reference) VALUES(d,who_issued,who,act,ref);
END $$;
ALTER FUNCTION paradise_routing.promote(uuid,uuid,uuid,bigint) RENAME TO apply_promotion;
REVOKE ALL ON FUNCTION paradise_routing.apply_promotion(uuid,uuid,uuid,bigint) FROM PUBLIC, :"operator_role";
CREATE FUNCTION paradise_gate.promote(a uuid,r uuid,w uuid,expected bigint,img text,proof text,d uuid) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE gate paradise_gate.decisions%ROWTYPE; applied_revision bigint; approved boolean;
BEGIN
 SELECT * INTO STRICT gate FROM paradise_gate.decisions WHERE id=d AND agent=a AND release=r AND worker=w AND revision=expected
   AND image=img AND provenance=proof FOR UPDATE;
 SELECT routing_revision INTO applied_revision FROM paradise_gate.promotions WHERE decision=d;
 IF FOUND THEN
   IF EXISTS(SELECT FROM paradise_routing.agents WHERE agent=a AND current_release=r AND revision=applied_revision) THEN RETURN applied_revision; END IF;
   RAISE EXCEPTION 'decision already consumed';
 END IF;
 PERFORM FROM paradise_gate.policy WHERE singleton AND epoch=gate.epoch FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'policy changed'; END IF;
 SELECT EXISTS(SELECT FROM paradise_gate.reviews v JOIN paradise_gate.reviewers g USING(issuer,subject)
   WHERE v.decision=d AND ((gate.state='review_required' AND v.action='approve') OR
    (gate.state='override_required' AND v.action='override' AND g.may_override))) INTO approved;
 IF gate.state<>'eligible' AND NOT approved THEN RAISE EXCEPTION 'release gate has not authorized promotion'; END IF;
 applied_revision:=paradise_routing.apply_promotion(a,r,w,expected);
 INSERT INTO paradise_gate.promotions(decision,routing_revision) VALUES(d,applied_revision);
 RETURN applied_revision;
END $$;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA paradise_gate FROM PUBLIC;
GRANT CONNECT ON DATABASE :"project_database" TO :"evaluator_role", :"review_role";
GRANT USAGE ON SCHEMA paradise_gate,paradise_routing TO :"evaluator_role", :"review_role";
GRANT USAGE ON SCHEMA paradise_gate TO :"operator_role";
GRANT EXECUTE ON FUNCTION paradise_routing.project_name() TO :"evaluator_role", :"review_role";
GRANT EXECUTE ON FUNCTION paradise_gate.record(uuid,uuid,uuid,bigint,text,text,text,text,text,uuid,uuid,text,text) TO :"evaluator_role";
GRANT EXECUTE ON FUNCTION paradise_gate.review(uuid,text,text,text,text) TO :"review_role";
GRANT EXECUTE ON FUNCTION paradise_gate.promote(uuid,uuid,uuid,bigint,text,text,uuid) TO :"operator_role";
COMMIT;

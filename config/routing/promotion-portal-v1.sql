-- Apply after gates-v1.sql with a dedicated project promotion login.
BEGIN;
SELECT current_database()=:'project_database' AND paradise_routing.project_name()=:'project_name'
 AND EXISTS (SELECT FROM pg_roles r WHERE r.rolname=:'promotion_role' AND r.rolcanlogin
   AND NOT (r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls)
   AND NOT EXISTS (SELECT FROM pg_auth_members m WHERE m.member=r.oid OR m.roleid=r.oid)
   AND NOT has_schema_privilege(r.oid,'paradise_gate','CREATE')
   AND NOT has_schema_privilege(r.oid,'paradise_routing','CREATE')
   AND NOT EXISTS (SELECT FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
     WHERE n.nspname IN ('paradise_gate','paradise_routing') AND c.relkind IN ('r','p')
     AND (has_any_column_privilege(r.oid,c.oid,'SELECT,INSERT,UPDATE') OR has_table_privilege(r.oid,c.oid,'DELETE,TRUNCATE')))
   AND NOT EXISTS (SELECT FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
     WHERE n.nspname IN ('paradise_gate','paradise_routing') AND p.proname<>'project_name'
     AND has_function_privilege(r.oid,p.oid,'EXECUTE'))) AS scoped \gset
\if :scoped
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected a dedicated project promotion login'; END $$;
\endif

CREATE TABLE paradise_gate.portal_promotions (
 decision uuid PRIMARY KEY REFERENCES paradise_gate.promotions(decision),
 issuer text NOT NULL, subject text NOT NULL
);
REVOKE ALL ON paradise_gate.portal_promotions FROM PUBLIC;

CREATE FUNCTION paradise_gate.promotion_options(a uuid) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
 SELECT jsonb_build_object('agentUID',s.agent,'currentReleaseUID',s.current_release,'revision',s.revision,
  'options',coalesce((SELECT jsonb_agg(to_jsonb(x) ORDER BY x."releaseUID",x.decision) FROM (
    SELECT w.release AS "releaseUID",w.worker AS "workerUID",d.id AS decision,d.state,d.reason,d.image,d.provenance,
      d.candidate_job AS "candidateJob",d.baseline_job AS "baselineJob",
      d.candidate_evidence AS "candidateEvidence",d.baseline_evidence AS "baselineEvidence",
      v.action AS review,
      coalesce(d.state='eligible' OR (d.state='review_required' AND v.action='approve' AND g.subject IS NOT NULL)
        OR (d.state='override_required' AND v.action='override' AND g.may_override),false) AS "ready"
    FROM paradise_routing.workers w
    LEFT JOIN paradise_gate.decisions d ON d.agent=w.agent AND d.release=w.release AND d.worker=w.worker
      AND d.revision=s.revision AND d.epoch=(SELECT epoch FROM paradise_gate.policy WHERE singleton)
    LEFT JOIN paradise_gate.reviews v ON v.decision=d.id
    LEFT JOIN paradise_gate.reviewers g ON g.issuer=v.issuer AND g.subject=v.subject
    WHERE w.agent=s.agent AND NOT w.retired AND w.release IS DISTINCT FROM s.current_release
      AND NOT EXISTS(SELECT FROM paradise_gate.promotions h JOIN paradise_gate.decisions old ON old.id=h.decision
       WHERE old.agent=w.agent AND old.release=w.release)
    ORDER BY w.release,d.recorded_at DESC,d.id LIMIT 100) x),'[]'::jsonb))
 FROM paradise_routing.agents s WHERE s.agent=a;
$$;

-- Delegate every gate, reviewer, evidence and epoch check to the existing
-- promotion function. The portal role cannot promote directly or edit a gate.
CREATE FUNCTION paradise_gate.promote_candidate(a uuid,r uuid,w uuid,expected bigint,img text,proof text,d uuid,actor_issuer text,actor_subject text)
RETURNS bigint LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE gate paradise_gate.decisions%ROWTYPE; head paradise_routing.agents%ROWTYPE; original paradise_gate.portal_promotions%ROWTYPE; applied bigint;
BEGIN
 IF coalesce(length(actor_issuer),0) NOT BETWEEN 1 AND 2048 OR coalesce(length(actor_subject),0) NOT BETWEEN 1 AND 255 THEN
   RAISE EXCEPTION 'verified actor required';
 END IF;
 SELECT * INTO STRICT gate FROM paradise_gate.decisions WHERE id=d AND agent=a AND release=r AND worker=w
   AND revision=expected AND image=img AND provenance=proof FOR UPDATE;
 PERFORM FROM paradise_gate.policy WHERE singleton AND epoch=gate.epoch FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'policy changed'; END IF;
 SELECT * INTO STRICT head FROM paradise_routing.agents WHERE agent=a FOR UPDATE;
 SELECT * INTO original FROM paradise_gate.portal_promotions WHERE decision=d;
 IF FOUND THEN
   IF original.issuer=actor_issuer AND original.subject=actor_subject AND head.current_release=r AND head.revision=expected+1 THEN RETURN head.revision; END IF;
   RAISE EXCEPTION 'promotion already consumed';
 END IF;
 IF head.revision<>expected OR head.current_release IS NOT DISTINCT FROM r OR EXISTS (
   SELECT FROM paradise_gate.promotions h JOIN paradise_gate.decisions old ON old.id=h.decision
   WHERE old.agent=a AND old.release=r)
 THEN RAISE EXCEPTION 'promotion requires a new candidate and current routing revision'; END IF;
 applied:=paradise_gate.promote(a,r,w,expected,img,proof,d);
 INSERT INTO paradise_gate.portal_promotions(decision,issuer,subject) VALUES(d,actor_issuer,actor_subject);
 RETURN applied;
END $$;
REVOKE ALL ON FUNCTION paradise_gate.promotion_options(uuid),paradise_gate.promote_candidate(uuid,uuid,uuid,bigint,text,text,uuid,text,text) FROM PUBLIC;
GRANT CONNECT ON DATABASE :"project_database" TO :"promotion_role";
GRANT USAGE ON SCHEMA paradise_gate,paradise_routing TO :"promotion_role";
GRANT EXECUTE ON FUNCTION paradise_routing.project_name(),paradise_gate.promotion_options(uuid),
 paradise_gate.promote_candidate(uuid,uuid,uuid,bigint,text,text,uuid,text,text) TO :"promotion_role";
COMMIT;

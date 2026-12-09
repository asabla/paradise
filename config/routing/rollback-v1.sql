-- Apply after gates-v1.sql as the project database owner.
BEGIN;
SELECT current_database()=:'project_database' AND paradise_routing.project_name()=:'project_name'
 AND EXISTS (SELECT FROM pg_roles r WHERE r.rolname=:'rollback_role' AND r.rolcanlogin
   AND NOT (r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls)
   AND NOT EXISTS (SELECT FROM pg_auth_members m WHERE m.member=r.oid OR m.roleid=r.oid)
   AND NOT has_schema_privilege(r.oid,'paradise_gate','CREATE')
   AND NOT has_schema_privilege(r.oid,'paradise_routing','CREATE')
   AND NOT EXISTS (SELECT FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
     WHERE n.nspname IN ('paradise_gate','paradise_routing') AND c.relkind IN ('r','p')
     AND (has_any_column_privilege(r.oid,c.oid,'INSERT,UPDATE') OR has_table_privilege(r.oid,c.oid,'DELETE,TRUNCATE')))
   AND NOT EXISTS (SELECT FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
     WHERE n.nspname IN ('paradise_gate','paradise_routing') AND p.proname<>'project_name'
     AND has_function_privilege(r.oid,p.oid,'EXECUTE'))) AS scoped \gset
\if :scoped
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected a dedicated project rollback login'; END $$;
\endif

CREATE TABLE paradise_gate.rollbacks (
 decision uuid PRIMARY KEY REFERENCES paradise_gate.promotions(decision),
 previous_release uuid NOT NULL, issuer text NOT NULL, subject text NOT NULL
);
REVOKE ALL ON paradise_gate.rollbacks FROM PUBLIC;

CREATE FUNCTION paradise_gate.rollback_options(a uuid) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
 SELECT jsonb_build_object('agentUID',s.agent,'currentReleaseUID',s.current_release,'revision',s.revision,
  'options',coalesce((SELECT jsonb_agg(to_jsonb(x) ORDER BY x."releaseUID",x.decision) FROM (
    SELECT w.release AS "releaseUID",w.worker AS "workerUID",d.id AS decision,d.state,d.reason,d.image,d.provenance
    FROM paradise_routing.workers w
    LEFT JOIN paradise_gate.decisions d ON d.agent=w.agent AND d.release=w.release AND d.worker=w.worker
      AND d.revision=s.revision AND d.epoch=(SELECT epoch FROM paradise_gate.policy WHERE singleton)
    WHERE w.agent=s.agent AND NOT w.retired AND w.release<>s.current_release
      AND EXISTS(SELECT FROM paradise_gate.promotions h JOIN paradise_gate.decisions old ON old.id=h.decision
       WHERE old.agent=w.agent AND old.release=w.release AND old.worker=w.worker)
    ORDER BY w.release,d.recorded_at DESC,d.id LIMIT 100) x),'[]'::jsonb))
 FROM paradise_routing.agents s WHERE s.agent=a;
$$;

CREATE FUNCTION paradise_gate.rollback(a uuid,r uuid,w uuid,expected bigint,img text,proof text,d uuid,actor_issuer text,actor_subject text)
RETURNS bigint LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE prior uuid; revision_now bigint; previous_actor paradise_gate.rollbacks%ROWTYPE; applied bigint;
BEGIN
 IF coalesce(length(actor_issuer),0) NOT BETWEEN 1 AND 2048 OR coalesce(length(actor_subject),0) NOT BETWEEN 1 AND 255 THEN
   RAISE EXCEPTION 'verified actor required';
 END IF;
 PERFORM FROM paradise_gate.decisions WHERE id=d AND agent=a AND release=r AND worker=w
   AND revision=expected AND image=img AND provenance=proof FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'decision does not match rollback'; END IF;
 SELECT current_release,revision INTO STRICT prior,revision_now FROM paradise_routing.agents WHERE agent=a FOR UPDATE;
 SELECT * INTO previous_actor FROM paradise_gate.rollbacks WHERE decision=d;
 IF FOUND THEN
   IF previous_actor.issuer=actor_issuer AND previous_actor.subject=actor_subject AND prior=r AND revision_now=expected+1 THEN RETURN revision_now; END IF;
   RAISE EXCEPTION 'rollback already consumed';
 END IF;
 IF prior IS NULL OR r=prior OR revision_now<>expected OR NOT EXISTS (
   SELECT FROM paradise_gate.promotions h JOIN paradise_gate.decisions old ON old.id=h.decision
   WHERE old.agent=a AND old.release=r AND old.worker=w AND h.routing_revision<=expected)
 THEN RAISE EXCEPTION 'rollback requires a previous promoted release and the current revision'; END IF;
 applied:=paradise_gate.promote(a,r,w,expected,img,proof,d);
 INSERT INTO paradise_gate.rollbacks(decision,previous_release,issuer,subject) VALUES(d,prior,actor_issuer,actor_subject);
 RETURN applied;
END $$;

REVOKE ALL ON FUNCTION paradise_gate.rollback_options(uuid),paradise_gate.rollback(uuid,uuid,uuid,bigint,text,text,uuid,text,text) FROM PUBLIC;
GRANT CONNECT ON DATABASE :"project_database" TO :"rollback_role";
GRANT USAGE ON SCHEMA paradise_gate,paradise_routing TO :"rollback_role";
GRANT EXECUTE ON FUNCTION paradise_routing.project_name(),paradise_gate.rollback_options(uuid),
 paradise_gate.rollback(uuid,uuid,uuid,bigint,text,text,uuid,text,text) TO :"rollback_role";
COMMIT;

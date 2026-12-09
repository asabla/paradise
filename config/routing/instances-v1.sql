-- Install after v1.sql in the same project database, as its migration owner.
BEGIN;
SELECT (EXISTS (SELECT FROM paradise_state.project WHERE singleton AND name=:'project_name')
    AND current_database()=:'project_database'
    AND has_function_privilege(:'router_role','paradise_routing.bind_session(uuid,uuid)','EXECUTE')
    AND has_function_privilege(:'operator_role','paradise_routing.promote(uuid,uuid,uuid,bigint)','EXECUTE')) AS correct_binding \gset
\if :correct_binding
\else
 DO $$ BEGIN RAISE EXCEPTION 'expected the configured routing roles and project'; END $$;
\endif
CREATE FUNCTION paradise_routing.project_name() RETURNS text LANGUAGE sql STABLE SECURITY DEFINER
SET search_path=pg_catalog,pg_temp AS $$ SELECT name FROM paradise_state.project WHERE singleton AND schema_version=1 $$;
ALTER TABLE paradise_routing.sessions ADD COLUMN pod_uid uuid, ADD COLUMN container_id text,
   ADD CHECK ((pod_uid IS NULL)=(container_id IS NULL));
CREATE FUNCTION paradise_routing.pin_instance(a uuid, s uuid, r uuid, pod uuid, incarnation text)
RETURNS TABLE(pinned_pod uuid, pinned_container text) LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    IF pod IS NULL OR incarnation IS NULL OR length(incarnation) NOT BETWEEN 1 AND 256 THEN
        RAISE EXCEPTION 'invalid runtime instance';
    END IF;
    PERFORM FROM paradise_routing.agents WHERE agent=a FOR UPDATE;
    UPDATE paradise_routing.sessions SET pod_uid=coalesce(pod_uid,pod), container_id=coalesce(container_id,incarnation)
        WHERE agent=a AND session=s AND release=r AND NOT finished RETURNING pod_uid,container_id INTO pinned_pod,pinned_container;
    IF NOT FOUND THEN RAISE EXCEPTION 'active session binding required'; END IF;
    RETURN NEXT;
END $$;
REVOKE ALL ON FUNCTION paradise_routing.project_name(), paradise_routing.pin_instance(uuid,uuid,uuid,uuid,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION paradise_routing.project_name() TO :"operator_role", :"router_role";
GRANT EXECUTE ON FUNCTION paradise_routing.pin_instance(uuid,uuid,uuid,uuid,text) TO :"router_role";
COMMIT;

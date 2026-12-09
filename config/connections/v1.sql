-- Install as the owner in the dedicated project database.
BEGIN;
CREATE SCHEMA paradise_connections;
REVOKE ALL ON SCHEMA paradise_connections FROM PUBLIC;
CREATE TABLE paradise_connections.settings (
    singleton boolean PRIMARY KEY CHECK (singleton), project text NOT NULL,
    writer name NOT NULL, retention_seconds bigint NOT NULL CHECK (retention_seconds BETWEEN 1 AND 9223372036)
);
INSERT INTO paradise_connections.settings VALUES (true, :'project', :'writer_role', :'retention_seconds');
CREATE TABLE paradise_connections.approvals (
    ticket uuid PRIMARY KEY, issuer text NOT NULL, subject text NOT NULL,
    revision text NOT NULL CHECK (revision ~ '^[a-f0-9]{64}$'),
    weekday text NOT NULL CHECK (weekday IN ('mon','tue','wed','thu','fri','sat','sun')),
    expires timestamptz NOT NULL, reviewer name NOT NULL DEFAULT session_user
);
CREATE TABLE paradise_connections.calls (
    id uuid PRIMARY KEY, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), issuer text NOT NULL,
    subject text NOT NULL, connection text NOT NULL, revision text NOT NULL, reviewer name,
    outcome text NOT NULL CHECK (outcome IN ('received','denied','unavailable','succeeded'))
);
CREATE FUNCTION paradise_connections.begin_call(p text,i text,s text,c text,r text,d text,required boolean,t uuid,id uuid)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE reviewer_name name; allowed boolean := false;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM paradise_connections.settings WHERE project=p AND writer=session_user)
       OR i='' OR s='' OR length(i)>2048 OR length(s)>2048 OR c !~ '^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$'
       OR r !~ '^[a-f0-9]{64}$' OR d NOT IN ('mon','tue','wed','thu','fri','sat','sun') THEN
        RAISE EXCEPTION 'invalid project connection';
    END IF;
    IF required THEN
        DELETE FROM paradise_connections.approvals WHERE ticket=t AND issuer=i AND subject=s
          AND revision=r AND weekday=d AND expires>clock_timestamp() RETURNING reviewer INTO reviewer_name;
        allowed:=FOUND;
    ELSE
        allowed:=t IS NULL;
    END IF;
    INSERT INTO paradise_connections.calls (id,issuer,subject,connection,revision,reviewer,outcome)
      VALUES(id,i,s,c,r,reviewer_name,CASE WHEN allowed THEN 'received' ELSE 'denied' END);
    RETURN allowed;
END $$;
CREATE FUNCTION paradise_connections.finish_call(p text,request uuid,result text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    IF result NOT IN ('succeeded','unavailable','denied') OR NOT EXISTS (
       SELECT 1 FROM paradise_connections.settings WHERE project=p AND writer=session_user) THEN
        RAISE EXCEPTION 'invalid connection outcome';
    END IF;
    UPDATE paradise_connections.calls SET outcome=result WHERE id=request AND outcome='received';
    IF NOT FOUND THEN RAISE EXCEPTION 'unknown or finished call'; END IF;
END $$;
CREATE FUNCTION paradise_connections.prune() RETURNS void LANGUAGE sql SET search_path=pg_catalog,pg_temp AS $$
    DELETE FROM paradise_connections.approvals WHERE expires <= clock_timestamp();
    DELETE FROM paradise_connections.calls WHERE recorded_at <= clock_timestamp() -
      (SELECT retention_seconds * interval '1 second' FROM paradise_connections.settings);
$$;
REVOKE ALL ON ALL TABLES IN SCHEMA paradise_connections FROM PUBLIC;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA paradise_connections FROM PUBLIC;
GRANT USAGE ON SCHEMA paradise_connections TO :"writer_role";
GRANT EXECUTE ON FUNCTION paradise_connections.begin_call(text,text,text,text,text,text,boolean,uuid,uuid),
    paradise_connections.finish_call(text,uuid,text) TO :"writer_role";
COMMIT;

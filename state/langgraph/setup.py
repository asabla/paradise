"""Install the pinned native saver in an existing Paradise project database."""

import argparse
from pathlib import Path

import psycopg
from langgraph.checkpoint.postgres import PostgresSaver
from psycopg import sql
from psycopg.rows import dict_row


def install(dsn, project, writer):
    with psycopg.connect(dsn, autocommit=True, row_factory=dict_row) as conn:
        project_row = conn.execute(
            "SELECT name FROM paradise_state.project WHERE singleton AND schema_version=1"
        ).fetchone()
        role = conn.execute(
            """SELECT NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolbypassrls)
               AND NOT pg_has_role(rolname,current_user,'MEMBER')
               AND has_table_privilege(oid,'paradise_state.project','SELECT') AS permitted
               FROM pg_roles WHERE rolname=%s""",
            (writer,),
        ).fetchone()
        if project_row != {"name": project} or role != {"permitted": True}:
            raise ValueError("project database and separate checkpoint writer required")

        # Each upstream migration records its version. The writer receives grants
        # only after the setup completes, so interrupted initial setup can be retried.
        conn.execute("SELECT pg_advisory_lock(1380275027, 45)")
        conn.execute("CREATE SCHEMA IF NOT EXISTS langgraph")
        owner = conn.execute(
            """SELECT nspowner=current_user::regrole AS owned
               FROM pg_namespace WHERE nspname='langgraph'"""
        ).fetchone()
        if owner != {"owned": True}:
            raise ValueError("the migration login must own the LangGraph schema")
        conn.execute("SET search_path=langgraph")
        PostgresSaver(conn).setup()
        with conn.transaction():
            for statement in (
                "GRANT USAGE ON SCHEMA langgraph TO {}",
                "GRANT SELECT ON langgraph.checkpoint_migrations TO {}",
                """GRANT SELECT, INSERT, UPDATE ON langgraph.checkpoints,
                   langgraph.checkpoint_blobs, langgraph.checkpoint_writes TO {}""",
            ):
                conn.execute(sql.SQL(statement).format(sql.Identifier(writer)))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dsn-file", required=True, type=Path)
    parser.add_argument("--project", required=True)
    parser.add_argument("--writer", required=True)
    args = parser.parse_args()
    install(args.dsn_file.read_text().strip(), args.project, args.writer)

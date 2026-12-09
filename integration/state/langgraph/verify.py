"""Write and restore two project-scoped native checkpoints using the real saver."""

import argparse
from pathlib import Path

import psycopg
from langgraph.checkpoint.base import empty_checkpoint
from langgraph.checkpoint.postgres import PostgresSaver
from langgraph.checkpoint.serde.jsonplus import JsonPlusSerializer
from psycopg.rows import dict_row

IDS = ["1ef4f797-8335-6428-8001-8a1503f9b875", "1ef4f797-8335-6428-8002-8a1503f9b875"]
TASK = "89f7fd53-84b9-40a9-b840-ced690bc0203"


def verify(dsn, project, publish):
    config = {"configurable": {"thread_id": "shared", "checkpoint_ns": ""}}
    serde = JsonPlusSerializer(pickle_fallback=False, allowed_msgpack_modules=[], allowed_json_modules=[])
    with psycopg.connect(dsn, autocommit=True, row_factory=dict_row, options="-c search_path=langgraph") as conn:
        saver = PostgresSaver(conn, serde=serde)
        if publish:
            parent = config
            for index, key in enumerate(IDS, start=1):
                cp = empty_checkpoint()
                cp.update(id=key, channel_values={"project": project, "bytes": bytes([0, index, 255])},
                          channel_versions={"project": index, "bytes": index})
                parent = saver.put(parent, cp, {"source": "input", "step": index}, cp["channel_versions"])
                saver.put_writes(parent, [("pending", bytes([index, 0]))], TASK)
        rows = list(saver.list(config))
        assert [row.config["configurable"]["checkpoint_id"] for row in rows] == IDS[::-1]
        for index, key in enumerate(IDS, start=1):
            wanted = {"configurable": {**config["configurable"], "checkpoint_id": key}}
            row = saver.get_tuple(wanted)
            assert row.checkpoint["channel_values"] == {"project": project, "bytes": bytes([0, index, 255])}
            assert row.checkpoint["channel_versions"] == {"project": index, "bytes": index}
            assert row.metadata["step"] == index
            assert row.pending_writes == [(TASK, "pending", bytes([index, 0]))]
            if index == 2:
                assert row.parent_config["configurable"]["checkpoint_id"] == IDS[0]
        try:
            conn.execute("ALTER TABLE checkpoint_migrations ADD COLUMN invalid integer")
        except psycopg.errors.InsufficientPrivilege:
            pass
        else:
            raise AssertionError("runtime writer changed the migration table")


parser = argparse.ArgumentParser()
parser.add_argument("dsn_file", type=Path)
parser.add_argument("project")
parser.add_argument("--publish", action="store_true")
args = parser.parse_args()
verify(args.dsn_file.read_text().strip(), args.project, args.publish)

"""Resume the exact graph interrupt from a previous process."""
import argparse
from pathlib import Path

import psycopg
from langgraph.checkpoint.postgres import PostgresSaver
from langgraph.checkpoint.serde.jsonplus import JsonPlusSerializer
from langgraph.types import Command
from psycopg.rows import dict_row

from application import workflow

parser = argparse.ArgumentParser()
parser.add_argument("operation", choices=("pause", "resume"))
parser.add_argument("dsn", type=Path)
parser.add_argument("project")
args = parser.parse_args()
cfg = {"configurable": {"thread_id": "review"}, "recursion_limit": 8}
serde = JsonPlusSerializer(pickle_fallback=False, allowed_json_modules=[],
                           allowed_msgpack_modules=[("langgraph.types", "Interrupt")])
with psycopg.connect(args.dsn.read_text().strip(), autocommit=True,
                     row_factory=dict_row, options="-c search_path=langgraph") as conn:
    app = workflow(PostgresSaver(conn, serde=serde))
    if args.operation == "pause":
        result = app.invoke({"value": args.project, "review": True}, cfg)
        assert len(result["__interrupt__"]) == 1 and "result" not in result
    else:
        previous = app.get_state(cfg)
        assert previous.next == ("review_input",) and previous.values["value"] == args.project
        result = app.invoke(Command(resume=True), cfg)
        assert result["approved"] and result["result"] == args.project and not app.get_state(cfg).next

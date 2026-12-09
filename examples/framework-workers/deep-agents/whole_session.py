"""Whole-session OpenShell entry point. No model, network, or caller-selected path."""
import asyncio
import fcntl
import hashlib
import json
import os
import re
import stat
import sys
import tempfile
from pathlib import Path

from .application import run


def bounded_file(path, maximum):
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, "rb") as stream:
        info = os.fstat(stream.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_size > maximum:
            raise ValueError("unsupported workspace file")
        value = stream.read(maximum + 1)
        if len(value) != info.st_size:
            raise ValueError("document changed during read")
        return value


async def turn(workspace):
    document = bounded_file(workspace / "document.txt", 8192).decode()
    state = workspace / ".paradise-deep-session"
    state.mkdir(mode=0o700, exist_ok=True)
    info = state.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.geteuid() or info.st_mode & 0o077:
        raise ValueError("private session directory required")
    with os.fdopen(os.open(state / "lock", os.O_CREAT | os.O_NOFOLLOW | os.O_RDWR | os.O_NONBLOCK, 0o600), "rb+") as lock:
        if not stat.S_ISREG(os.fstat(lock.fileno()).st_mode):
            raise ValueError("private session lock required")
        fcntl.flock(lock, fcntl.LOCK_EX)
        checkpoint = state / "checkpoint.json"
        try:
            last = json.loads(bounded_file(checkpoint, 512))
        except FileNotFoundError:
            last = {"version": 1, "turn": 0, "digest": None}
        if (last.get("version") != 1 or type(last.get("turn")) is not int
                or not 0 <= last["turn"] < 2**53
                or (last["turn"] and not re.fullmatch(r"sha256:[0-9a-f]{64}", last["digest"]))):
            raise ValueError("invalid session checkpoint")
        # The native read_file tool sees only the current document and the
        # previous completed digest. The framework never receives a host path.
        frame = json.dumps({"previous": last["digest"], "document": document})
        result = json.loads(await run(frame))
        if result != json.loads(frame):
            raise ValueError("native document read failed")
        digest = "sha256:" + hashlib.sha256(result["document"].encode()).hexdigest()
        if digest == last["digest"]:
            return digest
        updated = {"version": 1, "turn": last["turn"] + 1, "digest": digest,
                   "previous": result["previous"]}
        with tempfile.NamedTemporaryFile(dir=state, delete=False) as staged:
            try:
                staged.write(json.dumps(updated).encode())
                staged.flush()
                os.fsync(staged.fileno())
                os.replace(staged.name, checkpoint)
            finally:
                Path(staged.name).unlink(missing_ok=True)
        directory = os.open(state, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(directory)
        finally:
            os.close(directory)
        return digest


if __name__ == "__main__":
    if len(sys.argv) != 1:
        sys.exit(2)
    try:
        print(asyncio.run(turn(Path("/sandbox"))))
    except Exception:
        sys.exit("workspace session unavailable")

"""Start the framework worker and authenticated Go host as one OCI workload."""
import os
from pathlib import Path
import signal
import subprocess
import sys
import time


def main():
    directory = Path("/tmp/paradise-framework")
    directory.mkdir(mode=0o700, exist_ok=True)
    socket = directory / "worker.sock"
    children = []

    def terminate(_signal, _frame):
        raise SystemExit(0)

    signal.signal(signal.SIGTERM, terminate)
    signal.signal(signal.SIGINT, terminate)
    os.umask(0o077)
    try:
        worker = subprocess.Popen([sys.executable, "/app/worker.py"])
        children.append(worker)
        deadline = time.monotonic() + 120
        while not socket.is_socket():
            if worker.poll() is not None or time.monotonic() > deadline:
                raise RuntimeError("framework worker failed to start")
            time.sleep(0.1)
        host = subprocess.Popen(["/app/runtime", *sys.argv[1:], "--framework-socket", str(socket)])
        children.append(host)
        while host.poll() is None and worker.poll() is None:
            time.sleep(0.2)
        return 1
    finally:
        for process in children:
            if process.poll() is None:
                process.terminate()
        for process in children:
            try:
                process.wait(timeout=3)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()


if __name__ == "__main__":
    sys.exit(main())

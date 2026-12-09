"""Private socket entry point for the packaged, offline framework examples."""
import asyncio
import json
import os
from pathlib import Path

import application


async def send(writer, kind, **fields):
    writer.write(json.dumps({"type": kind, **fields}, allow_nan=False).encode() + b"\n")
    await writer.drain()


async def handle(reader, writer):
    task = disconnect = None
    try:
        request = json.loads(await reader.readline())
        if request["version"] != "paradise.framework/v1":
            raise ValueError("unsupported protocol")
        data = request["input"]
        if not isinstance(data["value"], str):
            raise ValueError("expected string value")
        if data.get("requireApproval"):
            await send(writer, "approval")
            if json.loads(await reader.readline()) != {"allow": True}:
                return
        if hasattr(application, "run_with_previous"):
            previous = request.get("previous", {}).get("value")
            task = asyncio.create_task(application.run_with_previous(data["value"], previous))
        else:
            task = asyncio.create_task(application.run(data["value"]))
        disconnect = asyncio.create_task(reader.read(1))
        done, _ = await asyncio.wait([task, disconnect], return_when=asyncio.FIRST_COMPLETED)
        if disconnect in done:
            return
        value = await task
        if not isinstance(value, str):
            raise ValueError("invalid workflow output")
        await send(writer, "output", data=value)
        result = {"value": value}
        if "previous" in request:
            result["previous"] = request["previous"]["value"]
        await send(writer, "result", data=result)
    except (BrokenPipeError, ConnectionResetError):
        pass
    except Exception:
        try:
            await send(writer, "failed")
        except ConnectionError:
            pass
    finally:
        tasks = [pending for pending in (task, disconnect) if pending is not None]
        for pending in tasks:
            pending.cancel()
        await asyncio.gather(*tasks, return_exceptions=True)
        writer.close()


async def main():
    socket = Path(os.environ.get("PARADISE_FRAMEWORK_SOCKET", "/tmp/paradise-framework/worker.sock"))
    socket.unlink(missing_ok=True)
    server = await asyncio.start_unix_server(handle, path=socket, limit=256 * 1024)
    os.chmod(socket, 0o660)
    async with server:
        await server.serve_forever()


if __name__ == "__main__":
    asyncio.run(main())

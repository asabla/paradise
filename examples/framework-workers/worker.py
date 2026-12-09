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
        decision = None

        async def approve():
            nonlocal decision
            if decision is not None:
                raise ValueError("overlapping approval request")
            decision = asyncio.get_running_loop().create_future()
            try:
                await send(writer, "approval")
                if await decision is not True:
                    raise ValueError("approval denied")
            finally:
                decision = None

        async def watch_host():
            while line := await reader.readline():
                message = json.loads(line)
                if (decision is None or decision.done() or not isinstance(message, dict)
                        or set(message) != {"allow"} or type(message["allow"]) is not bool):
                    raise ValueError("unexpected host response")
                decision.set_result(message["allow"])

        async def execute():
            previous = request.get("previous", {}).get("value")
            if hasattr(application, "run_checkpointed"):
                return await application.run_checkpointed(data["value"], request.get("previous"), data.get("requireApproval", False), approve)
            if data.get("requireApproval"):
                await approve()
            if hasattr(application, "run_with_previous"):
                value = await application.run_with_previous(data["value"], previous)
            else:
                value = await application.run(data["value"])
            result = {"value": value}
            if previous is not None:
                result["previous"] = previous
            return result

        task = asyncio.create_task(execute())
        disconnect = asyncio.create_task(watch_host())
        done, _ = await asyncio.wait([task, disconnect], return_when=asyncio.FIRST_COMPLETED)
        if disconnect in done:
            return
        result = await task
        if not isinstance(result.get("value"), str):
            raise ValueError("invalid workflow output")
        await send(writer, "output", data=result["value"])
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

import { createServer } from "node:net";
import { chmod, mkdir, rm } from "node:fs/promises";
import { once } from "node:events";
import { dirname, isAbsolute } from "node:path";
import { configuration, turn } from "./application.mjs";

process.umask(0o077);
await configuration();
const path =
  process.env.PARADISE_FRAMEWORK_SOCKET ||
  "/tmp/paradise-framework/worker.sock";
if (!isAbsolute(path)) throw new Error("Absolute worker socket required");
await mkdir(dirname(path), { recursive: true, mode: 0o700 });
await rm(path, { force: true });
let active = 0;
const server = createServer((socket) => {
  if (active >= 4) {
    socket.destroy();
    return;
  }
  active++;
  const ac = new AbortController();
  const send = (item) => socket.write(JSON.stringify(item) + "\n");
  let pending = Buffer.alloc(0),
    started = false,
    decision;
  function stop() {
    ac.abort();
    if (decision) {
      decision(false);
      decision = undefined;
    }
  }
  socket.once("close", () => {
    stop();
    active--;
  });
  socket.on("error", stop);
  socket.once("end", stop);
  const approve = async () => {
    if (decision || ac.signal.aborted) return false;
    const allowed = new Promise((resolve) => {
      decision = resolve;
    });
    send({ type: "approval" });
    return await allowed;
  };
  async function execute(msg) {
    try {
      if (msg.input.requireApproval && !(await approve()))
        throw new Error("Approval denied");
      const result = await turn(msg.input.value, msg.previous, {
        signal: ac.signal,
        emit: (v) => send({ type: "output", data: v }),
        approve,
      });
      if (!ac.signal.aborted) send({ type: "result", data: result });
    } catch {
      if (!ac.signal.aborted) send({ type: "failed" });
    } finally {
      socket.end();
    }
  }
  socket.on("data", (chunk) => {
    pending = Buffer.concat([pending, chunk]);
    if (pending.length > 256 * 1024) {
      socket.destroy();
      return;
    }
    let end;
    while ((end = pending.indexOf(10)) >= 0) {
      try {
        const msg = JSON.parse(pending.subarray(0, end));
        pending = pending.subarray(end + 1);
        if (decision && typeof msg.allow === "boolean") {
          const reply = decision;
          decision = undefined;
          reply(msg.allow);
        } else if (
          !started &&
          msg.version === "paradise.framework/v1" &&
          typeof msg.input?.value === "string"
        ) {
          started = true;
          void execute(msg);
        } else throw new Error("Invalid worker message");
      } catch {
        socket.destroy();
        return;
      }
    }
  });
});
server.listen(path);
await once(server, "listening");
await chmod(path, 0o660);

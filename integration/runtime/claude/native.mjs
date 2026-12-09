import assert from "node:assert/strict";
import { fork } from "node:child_process";
import { createHash } from "node:crypto";
import { once } from "node:events";
import { mkdtemp, mkdir, rm, writeFile } from "node:fs/promises";
import http from "node:http";
import { createConnection } from "node:net";
import { createInterface } from "node:readline";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

if (process.argv[2] === "turn") {
  const { turn } = await import(process.env.TEST_CLAUDE_APPLICATION);
  const controller = new AbortController();
  process.on("message", async (msg) => {
    if (msg.abort) {
      controller.abort();
      return;
    }
    const observations = [];
    console.info = (line) => {
      const row = JSON.parse(line);
      assert.equal(row.schema, "paradise.claude-observation/v1");
      assert.ok(Object.keys(row).every(key =>
        ["schema", "operation", "outcome", "durationMs", "inputTokens", "outputTokens"].includes(key)
      ));
      assert.ok(Number.isFinite(row.durationMs) && row.durationMs >= 0);
      observations.push(row);
    };
    let approvals = 0;
    let output = "";
    try {
      const result = await turn(msg.prompt, msg.previous, {
        signal: controller.signal,
        emit: (text) => {
          output += text;
        },
        approve: async () => {
          approvals++;
          return msg.allow;
        },
      });
      process.send({ result, output, approvals, observations }, () => process.disconnect());
    } catch (err) {
      process.send({ error: err.message, observations }, () => process.disconnect());
    }
  });
} else if (process.argv[2] === "socket") {
  const workerEntry = new URL(
    "worker.mjs",
    process.env.TEST_CLAUDE_APPLICATION,
  );
  await import(workerEntry);
  const socket = createConnection(process.env.PARADISE_FRAMEWORK_SOCKET);
  await once(socket, "connect");
  socket.write(
    JSON.stringify({
      version: "paradise.framework/v1",
      input: { value: "verify the mounted project document" },
    }) + "\n",
  );
  let approvals = 0;
  for await (const line of createInterface({ input: socket })) {
    const frame = JSON.parse(line);
    if (frame.type === "approval") {
      approvals++;
      socket.write('{"allow":true}\n');
    }
    if (frame.type === "result") {
      assert.equal(approvals, 1);
      assert.equal(frame.data.value, "digest approved");
      socket.destroy();
      process.exit(0);
    }
  }
  throw new Error("Private socket closed before result");
} else {
  await verify();
}

async function verify() {
  const state = await mkdtemp(join(tmpdir(), "claude-conformance-"));
  const root = join(state, "sessions");
  await mkdir(root, { mode: 0o700 });
  const key = process.env.TEST_MOUNTED_PROVIDER_KEY ?? join(state, "provider-key");
  const document = join(state, "document");
  if (!process.env.TEST_MOUNTED_PROVIDER_KEY) await writeFile(key, "synthetic-private-connector", { mode: 0o600 });
  await writeFile(document, "office hours", { mode: 0o600 });
  const digest = createHash("sha256").update("office hours").digest("hex");
  let onPending;
  let calls = 0;
  const histories = [];
  const toolLists = [];
  const server = http.createServer(async (req, res) => {
    if (req.headers["x-api-key"] !== "synthetic-private-connector") {
      res.writeHead(401).end();
      return;
    }
    if (req.url.split("?")[0] === "/v1/messages/count_tokens") {
      res
        .writeHead(200, { "content-type": "application/json" })
        .end('{"input_tokens":10}');
      return;
    }
    if (req.url.split("?")[0] !== "/v1/messages") {
      res.writeHead(404).end();
      return;
    }
    let raw = "";
    for await (const chunk of req) raw += chunk;
    const request = JSON.parse(raw);
    const history = JSON.stringify(request.messages);
    const last = JSON.stringify(request.messages.at(-1));
    histories.push(history);
    toolLists.push((request.tools || []).map((t) => t.name));
    calls++;
    if (last.includes("pending turn")) {
      onPending();
      return;
    }
    if (last.includes("unavailable provider")) {
      res
        .writeHead(401, { "content-type": "application/json" })
        .end(
          JSON.stringify({
            type: "error",
            error: {
              type: "authentication_error",
              message: "Fixture unavailable",
            },
          }),
        );
      return;
    }
    const wantsTool =
      last.includes("verify the mounted project document") &&
      !last.includes("tool_result");
    const answer = last.includes(digest)
      ? "digest approved"
      : last.includes("Document access denied")
        ? "digest denied"
        : last.includes("second turn")
          ? "restored turn"
          : "first reply";
    const name = "mcp__workspace__document_digest";
    const event = (type, data) =>
      res.write(
        "event: " +
          type +
          "\ndata: " +
          JSON.stringify({ type, ...data }) +
          "\n\n",
      );
    res.writeHead(200, {
      "content-type": "text/event-stream",
      "cache-control": "no-cache",
    });
    event("message_start", {
      message: {
        id: "msg_fixture_" + calls,
        type: "message",
        role: "assistant",
        model: request.model,
        content: [],
        stop_reason: null,
        stop_sequence: null,
        usage: { input_tokens: 8, output_tokens: 0 },
      },
    });
    event("content_block_start", {
      index: 0,
      content_block: wantsTool
        ? { type: "tool_use", id: "toolu_fixture_" + calls, name, input: {} }
        : { type: "text", text: "" },
    });
    event("content_block_delta", {
      index: 0,
      delta: wantsTool
        ? { type: "input_json_delta", partial_json: "{}" }
        : { type: "text_delta", text: answer },
    });
    event("content_block_stop", { index: 0 });
    event("message_delta", {
      delta: {
        stop_reason: wantsTool ? "tool_use" : "end_turn",
        stop_sequence: null,
      },
      usage: { output_tokens: 3 },
    });
    event("message_stop", {});
    res.end();
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  const env = {
    ...process.env,
    PARADISE_CLAUDE_STATE: root,
    PARADISE_CLAUDE_MODEL: "claude-sonnet-4-6",
    PARADISE_CLAUDE_ORIGIN: "http://127.0.0.1:" + server.address().port,
    PARADISE_CLAUDE_MAX_USD: "0.5",
    PARADISE_CLAUDE_KEY_FILE: key,
    PARADISE_CLAUDE_DOCUMENT: document,
  };
  async function invoke(
    prompt,
    previous,
    allow = false,
    cancel = false,
    overrides = {},
  ) {
    const child = fork(fileURLToPath(import.meta.url), ["turn"], {
      env: { ...env, ...overrides },
      stdio: ["ignore", "inherit", "inherit", "ipc"],
    });
    const timeout = setTimeout(() => child.kill("SIGKILL"), 45000);
    try {
      const reply = once(child, "message");
      const exit = once(child, "exit").then(([code]) => {
        throw new Error("Worker exited before reply: " + code);
      });
      onPending = () => {
        if (cancel) child.send({ abort: true });
      };
      child.send({ prompt, previous, allow });
      return await Promise.race([reply.then(([message]) => message), exit]);
    } finally {
      clearTimeout(timeout);
      if (child.connected) child.disconnect();
    }
  }
  try {
    assert.match(
      (
        await invoke("disabled", null, false, false, {
          PARADISE_CLAUDE_MODEL: "",
        })
      ).error,
      /required/,
    );
    assert.equal(calls, 0);
    const first = await invoke("first turn");
    assert.equal(first.result?.value, "first reply", first.error);
    assert.equal(first.output, "first reply");
    const measured = first.observations.find(row => row.operation === "invoke_agent");
    assert.deepEqual([measured.outcome, measured.inputTokens, measured.outputTokens], ["completed", 8, 3]);
    const second = await invoke("second turn", first.result);
    assert.equal(second.result?.value, "restored turn", second.error);
    assert.equal(second.result.nativeSession, first.result.nativeSession);
    assert.notEqual(second.result.nativeRevision, first.result.nativeRevision);
    assert.ok(histories.at(-1).includes("first reply"));
    const fresh = await invoke("second turn");
    assert.equal(fresh.result?.value, "restored turn", fresh.error);
    assert.notEqual(fresh.result.nativeSession, first.result.nativeSession);
    assert.ok(!histories.at(-1).includes("first reply"));
    for (const allow of [true, false]) {
      const response = await invoke(
        "verify the mounted project document",
        null,
        allow,
      );
      assert.equal(response.approvals, 1, response.error);
      assert.equal(response.observations.find(row => row.operation === "execute_tool").outcome, allow ? "completed" : "denied");
      assert.equal(
        response.result.value,
        allow ? "digest approved" : "digest denied",
      );
      assert.equal(histories.at(-1).includes(digest), allow);
    }
    assert.ok(
      toolLists.every((names) =>
        names.every((name) => name === "mcp__workspace__document_digest"),
      ),
    );
    for (const [prompt, cancel, expected] of [
      ["pending turn", true, "cancelled"],
      ["unavailable provider", false, "failed"],
    ]) {
      const failed = await invoke(prompt, first.result, false, cancel);
      assert.ok(failed.error);
      assert.equal(failed.observations.find(row => row.operation === "invoke_agent").outcome, expected);
    }
    const replay = await invoke("second turn", first.result);
    assert.equal(replay.result?.value, "restored turn", replay.error);
    assert.ok(!histories.at(-1).includes("pending turn"));
    const socketChild = fork(fileURLToPath(import.meta.url), ["socket"], {
      env: { ...env, PARADISE_FRAMEWORK_SOCKET: join(state, "socket") },
      stdio: ["ignore", "inherit", "inherit", "ipc"],
    });
    const watchdog = setTimeout(() => socketChild.kill("SIGKILL"), 45000);
    try {
      assert.equal((await once(socketChild, "exit"))[0], 0);
    } finally {
      clearTimeout(watchdog);
    }
    console.log(
      "Verified native Claude streaming, restart, isolated sessions, consent, cancellation and provider refusal against loopback Messages transport.",
    );
  } finally {
    server.closeAllConnections();
    server.close();
    await rm(state, { recursive: true, force: true });
  }
}

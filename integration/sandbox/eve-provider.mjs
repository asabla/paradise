import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import {
  documentEnvironment,
  OpenShell,
} from "../../examples/framework-workers/eve/agent/lib/openshell.mjs";

assert.ok(OpenShell.environment());
const env = documentEnvironment();
const artifact = await env.prepare({ isEmpty: true });
await assert.rejects(env.prepare({ isEmpty: false }));
const b = JSON.parse(
  await readFile(process.env.PARADISE_EVE_BINDING_FILE, "utf8"),
);
const ctx = { session: { id: b.eveSession }, kind: "session" };
await assert.rejects(
  env.start({ ...ctx, session: { id: "other" } }, undefined, artifact),
);
await assert.rejects(env.start(ctx, { egress: "allow-all" }, artifact));
const { connection, state } = await env.start(ctx, undefined, artifact);
const digest = process.env.PARADISE_EVE_EXPECT_DIGEST + "\n";
const options = {
  command: "/usr/local/bin/paradise-document",
  workingDirectory: "/sandbox",
  env: {},
};
for (const invalid of [
  { ...options, command: "pwd" },
  { ...options, env: { PATH: "/tmp" } },
  { ...options, workingDirectory: "/tmp" },
])
  await assert.rejects(connection.spawn(invalid));
await assert.rejects(connection.readFile({ path: "/sandbox/private" }));
await assert.rejects(connection.writeFiles({ files: [] }));
await assert.rejects(connection.removePath({ path: "/sandbox/document.txt" }));
const processResult = await connection.spawn(options);
assert.equal(await new Response(processResult.stdout).text(), digest);
assert.equal((await processResult.wait()).exitCode, 0);
const cancelled = await connection.spawn(options);
await cancelled.kill();
assert.equal((await cancelled.wait()).exitCode, 130);
await connection.stop();
const origin =
  process.env.PARADISE_EVE_PROJECT_ORIGIN +
  "/v1/projects/" +
  b.project +
  "/workspaces/" +
  b.session;
const token = (
  await readFile(process.env.PARADISE_EVE_WORKSPACE_TOKEN_FILE, "utf8")
).trim();
async function phase(name) {
  for (let i = 0; i < 90; i++) {
    const r = await fetch(origin, {
      headers: { Authorization: "Bearer " + token },
    });
    assert.equal(r.status, 200);
    const value = await r.json();
    assert.equal(value.uid, state.uid);
    if (value.phase === name) return;
    await new Promise((resolve) => setTimeout(resolve, 1000));
  }
  assert.fail("Workspace did not reach " + name);
}
await phase("Stopped");
await assert.rejects(
  env.resume(ctx, artifact, {
    ...state,
    uid: "00000000-0000-4000-8000-000000000001",
  }),
);
const resumed = await documentEnvironment().resume(
  ctx,
  artifact,
  JSON.parse(JSON.stringify(state)),
);
assert.equal(
  new TextDecoder().decode(
    await resumed.readFile({ path: "/sandbox/document.sha256" }),
  ),
  digest,
);
await env.onSessionEnd(ctx, state, {});
await phase("Retired");
await env.onSessionEnd(ctx, state, {});
console.log(
  "Verified Eve provider lifecycle, bounded OpenShell process, read, cancellation, reconnection and retirement.",
);

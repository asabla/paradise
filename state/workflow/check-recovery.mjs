// Exercise the native storage API without starting or exposing a queue worker.
import assert from "node:assert/strict";
import { readFile, writeFile } from "node:fs/promises";
import { createWorld } from "@workflow/world-postgres";

const [dsnFile, project, operation, runFile] = process.argv.slice(2);
const connectionString = (await readFile(dsnFile, "utf8")).trim();
const world = createWorld({ connectionString, jobPrefix: project });
let runId = (await readFile(runFile,"utf8")).trim();
const waitId = "wait_project_checkpoint";
const deploymentId = "fixture-v1";
const input = new TextEncoder().encode(project);
const specVersion = 9;

try {
  if (operation === "publish") {
    const created = await world.events.create(runId, {
      eventType: "run_created", specVersion,
      eventData: { deploymentId, workflowName: "checkpoint-fixture", input },
    });
    if (!runId) {
      runId = created.event.runId;
      await writeFile(runFile, runId);
    }
    const initial = await world.events.list({ runId });
    const first = initial.snapshot.seqInBand;
    await world.events.create(runId, { eventType: "run_started", specVersion },
      { inBand: true, expectedSeqInBand: first });
    await world.events.create(runId, {
      eventType: "wait_created", correlationId: waitId, specVersion,
      eventData: { resumeAt: new Date("2030-01-01T00:00:00Z") },
    }, { inBand: true, expectedSeqInBand: first + 1 });
  }
  const run = await world.runs.get(runId);
  assert.equal(run.status, "running");
  assert.equal(run.deploymentId, deploymentId);
  assert.equal(run.workflowName, "checkpoint-fixture");
  assert.deepEqual(new Uint8Array(run.input), input);
  const page = await world.events.list({ runId, sortOrder: "asc" });
  assert.deepEqual(page.data.map((event) => event.eventType), ["run_created", "run_started", "wait_created"]);
  assert.deepEqual(page.data.map((event) => event.eventId), [
    "evnt_00000000000000000000000001", "evnt_00000000000000000000000002",
    "evnt_00000000000000000000000003",
  ]);
  assert.equal(page.data[0].specVersion, specVersion);
  assert.equal(page.data[2].correlationId, waitId);
  if (operation === "resume") {
    await world.events.create(runId, {
      eventType: "wait_completed", correlationId: waitId, specVersion,
      eventData: { resumeAt: new Date("2030-01-01T00:00:00Z") },
    }, { inBand: true, expectedSeqInBand: page.snapshot.seqInBand });
    const continued = await world.events.list({ runId, sortOrder: "asc" });
    assert.equal(continued.data[3].eventType, "wait_completed");
    assert.equal(continued.data[3].eventId, "evnt_00000000000000000000000004");
  }
} finally {
  await world.close();
}

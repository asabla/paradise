import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { randomUUID } from "node:crypto";
import { AgentCard, SendMessageRequest, TaskState } from "@a2a-js/sdk";
import { ClientFactory, RestTransportFactory } from "@a2a-js/sdk/client";
import { EventSchema, RunAgentInputSchema } from "@ag-ui/core/schemas";

const base = process.env.PARADISE_RUNTIME_TEST_URL;
const token = async user => (await readFile(`${process.env.PARADISE_PROJECT_TEST_DIR}/${user}.token`, "utf8")).trim();
const headers = async user => ({Authorization: `Bearer ${await token(user)}`, "Content-Type": "application/json"});
const card = AgentCard.fromJSON(await (await fetch(base + "/.well-known/agent-card.json")).json());
assert.equal(card.supportedInterfaces[0].url, "https://client.example.invalid/a2a");
assert.equal(card.capabilities.streaming, true);
async function client(user) {
  // Use the fixture Pod port forward for the single origin in this test card.
  const fetchImpl = async (url, init) => {
    const target = new URL(url);
    assert.equal(target.origin, "https://client.example.invalid");
    const hdr = new Headers(init.headers);
    hdr.set("Authorization", "Bearer " + await token(user));
    return fetch(base + target.pathname + target.search, {...init, headers: hdr, redirect: "error"});
  };
  return new ClientFactory({transports: [new RestTransportFactory({fetchImpl})]}).createFromAgentCard(card);
}
const owner = await client("bob");
const other = await client("worker");
const message = text => SendMessageRequest.fromJSON({message: {messageId: randomUUID(), role: "ROLE_USER", parts: [{text}]}});
const task = await owner.sendMessage(message("first"));
assert.equal(task.status.state, TaskState.TASK_STATE_COMPLETED);
assert.equal(task.artifacts[0].parts[0].content.value, "first");
assert.equal((await owner.getTask({id: task.id})).contextId, task.contextId);
await assert.rejects(other.getTask({id: task.id}));
const streamed = [];
for await (const event of owner.sendMessageStream(message("second"))) streamed.push(event.payload);
assert.equal(streamed[0].$case, "task");
assert.equal(streamed.at(-1).value.status.state, TaskState.TASK_STATE_COMPLETED);
assert.ok(streamed.some(event => event.value.artifact?.parts[0].content.value === "second" || event.value.artifacts?.[0]?.parts[0].content.value === "second"));
const runtime = "/runtime/v1/projects/alpha/runs";
const held = await fetch(base + runtime, {method:"POST", headers:await headers("worker"), body:JSON.stringify({profile:"session",input:{value:"wait",requireApproval:true}})});
assert.equal(held.status,202);
const {id} = await held.json();
assert.equal((await other.cancelTask({id})).status.state,TaskState.TASK_STATE_CANCELED);
assert.equal((await fetch(base + "/a2a/tasks/" + task.id)).status,401);
const versionError = await fetch(base + "/a2a/tasks/" + task.id,{headers:{...await headers("bob"), "A2A-Version":"0.3"}});
assert.equal(versionError.status,400);
assert.equal((await versionError.json()).type,"https://a2a-protocol.org/errors/version-not-supported");

const input = RunAgentInputSchema.parse({threadId:randomUUID(),runId:randomUUID(),protocolVersion:"1.0",messages:[{id:randomUUID(),role:"user",content:"hello"}]});
const invoke = (user,data) => headers(user).then(h => fetch(base+"/ag-ui",{method:"POST",headers:h,body:JSON.stringify(data)}));
const ui = await invoke("bob",input);
assert.equal(ui.status,200);
const uiRun = ui.headers.get("X-Paradise-Run-ID");
assert.notEqual(uiRun,input.runId);
const events = (await ui.text()).split("\n").filter(s=>s.startsWith("data: ")).map(s=>EventSchema.parse(JSON.parse(s.slice(6))));
assert.deepEqual(events.map(e=>e.type),["RUN_STARTED","TEXT_MESSAGE_START","TEXT_MESSAGE_CONTENT","TEXT_MESSAGE_END","RUN_FINISHED"]);
assert.equal(events[0].runId,input.runId);
assert.equal(events.at(-1).threadId,input.threadId);
assert.equal(events[2].delta,"hello");
assert.equal((await fetch(base+runtime+"/"+uiRun,{headers:await headers("worker")})).status,404);
assert.equal((await invoke("alice",input)).status,403);
assert.equal((await invoke("bob",{...input,tools:[{name:"unsupported",description:"none"}]})).status,400);
console.log("Verified native A2A client tasks, streams, cancellation and AG-UI schema events.");

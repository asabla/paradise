// Opt-in qualification against the operator's explicitly configured provider.
import assert from "node:assert/strict";
import { turn } from "../../../examples/framework-workers/claude/application.mjs";

const controls = {
  signal: AbortSignal.timeout(45000),
  emit() {},
  approve: async () => false,
};
const first = await turn("Reply with exactly READY.", null, controls);
assert.equal(first.value.trim(), "READY");
const resumed = await turn(
  "Repeat the single word from your last reply.",
  first,
  controls,
);
assert.equal(resumed.nativeSession, first.nativeSession);
assert.equal(resumed.value.trim(), "READY");
console.log(
  "Approved provider completed a native turn and restored its session.",
);

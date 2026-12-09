import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
const [endpoint, tokenFile, turn] = process.argv.slice(2);
const ac = new AbortController();
const timer = setTimeout(() => ac.abort(), 100000);
try {
  const r = await fetch(endpoint, {
    headers: {
      Authorization: "Bearer " + (await readFile(tokenFile, "utf8")).trim(),
    },
    signal: ac.signal,
  });
  assert.equal(r.status, 200);
  let buffer = "";
  const decoder = new TextDecoder();
  let completed = 0,
    received = false;
  for await (const chunk of r.body) {
    buffer += decoder.decode(chunk, { stream: true });
    if (buffer.length > 2 ** 20) throw new Error("Unbounded Eve stream frame");
    let idx;
    while ((idx = buffer.indexOf("\n")) >= 0) {
      const frame = buffer.slice(0, idx);
      buffer = buffer.slice(idx + 1);
      if (!frame.trim()) continue;
      const row = JSON.parse(frame);
      for (const event of row.facts ?? []) {
        if (event.type === "content.completed" && event.data.kind === "text")
          received = true;
        if (event.type === "turn.settled") {
          assert.equal(
            event.data.outcome,
            "completed",
            "Native Eve turn did not complete",
          );
          if (++completed === Number(turn)) {
            assert.ok(received, "No native reply recorded");
            ac.abort();
            process.exit(0);
          }
        }
      }
    }
  }
  throw new Error("Eve stream ended before the requested turn");
} finally {
  clearTimeout(timer);
}

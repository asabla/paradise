import { defineInstrumentation } from "eve/instrumentation";

// The local collector reads these workload measurements. Authoritative project,
// run and release identities come from the platform's verified routing record.
function interval(operation: string, outcome: string, start: unknown, usage?: { inputTokens?: number, outputTokens?: number }) {
  if (typeof start !== "number" || !Number.isFinite(start)) return;
  const result = ["completed", "failed", "cancelled", "denied", "interrupted"].includes(outcome) ? outcome : "other";
  const counts: Record<string, number> = {};
  for (const key of ["inputTokens", "outputTokens"] as const) {
    const value = usage?.[key];
    if (typeof value === "number" && Number.isSafeInteger(value) && value >= 0) counts[key] = value;
  }
  console.info(JSON.stringify({schema:"paradise.eve-observation/v1", operation, outcome:result, durationMs:Math.max(0, Date.now()-start), ...counts}));
}

export default defineInstrumentation({
  tracePolicy: () => ({ emit: true, recordInputs: false, recordOutputs: false }),
  events: {
    "turn.started": (_event, ctx) => { ctx.state.set(Date.now()); },
    "turn.settled": (event, ctx) => { interval("invoke_agent", event.outcome, ctx.state.get()); },
    "model.call.started": (_event, ctx) => { ctx.state.set(Date.now()); },
    "model.call.settled": (event, ctx) => { interval("chat", event.outcome, ctx.state.get(), event.outcome === "completed" ? event.usage : undefined); },
    "call.requested": (_event, ctx) => { ctx.state.set(Date.now()); },
    "call.settled": (event, ctx) => { interval("execute_tool", event.outcome, ctx.state.get()); },
  },
});

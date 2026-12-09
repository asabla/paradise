import { readFile } from "node:fs/promises";
import { setTimeout as delay } from "node:timers/promises";
import {
  defineSandboxProvider,
  SandboxSessionGoneError,
} from "eve/sandbox/provider";

const uuid = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/;
const profile = "paradise.openshell.document/v1";
const command = "/usr/local/bin/paradise-document";
const file = "/sandbox/document.sha256";

function origin(value) {
  const url = new URL(value);
  if (
    url.origin !== value ||
    !(
      (url.protocol === "https:" &&
        (/^[a-z0-9-]+\.[a-z0-9-]+\.svc$/.test(url.hostname) ||
          url.hostname === "127.0.0.1")) ||
      (url.protocol === "http:" && url.hostname === "127.0.0.1")
    )
  )
    throw new Error("Explicit private project API origin required");
  return url.origin;
}

async function bound(ctx) {
  // Project the operator's per-session binding into this trusted worker only.
  const b = JSON.parse(
    await readFile(process.env.PARADISE_EVE_BINDING_FILE, "utf8"),
  );
  if (
    ctx.kind !== "session" ||
    ctx.session.id !== b.eveSession ||
    !uuid.test(b.session) ||
    !uuid.test(b.run) ||
    !/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(b.project)
  )
    throw new Error("Sandbox session binding unavailable");
  return b;
}

async function api(base, path, method, signal, headers = {}) {
  const token = (
    await readFile(process.env.PARADISE_EVE_WORKSPACE_TOKEN_FILE, "utf8")
  ).trim();
  if (!token || /\s/.test(token))
    throw new Error("Workspace credential unavailable");
  const limit = AbortSignal.timeout(20000);
  const res = await fetch(origin(base) + path, {
    method,
    redirect: "error",
    signal: signal ? AbortSignal.any([limit, signal]) : limit,
    headers: { Authorization: "Bearer " + token, ...headers },
  });
  if (res.status === 404)
    throw new SandboxSessionGoneError("Bound workspace unavailable");
  if (!res.ok) throw new Error("Workspace request failed (" + res.status + ")");
  return await res.json();
}

function workspace(b, method = "GET", action = "", signal, headers) {
  return api(
    process.env.PARADISE_EVE_PROJECT_ORIGIN,
    "/v1/projects/" + b.project + "/workspaces/" + b.session + action,
    method,
    signal,
    headers,
  );
}

async function transition(b, uid, action, signal) {
  const state = await workspace(b, "GET", "", signal);
  if (state.uid !== uid) throw new Error("Workspace identity changed");
  return await workspace(b, "POST", "/" + action, signal, {
    "X-Workspace-UID": uid,
    "If-Match": '"' + state.resourceVersion + '"',
  });
}

async function ready(b, uid, signal) {
  for (let i = 0; i < 90; i++) {
    const s = await workspace(b, "GET", "", signal);
    if (s.uid !== uid || s.desired !== "Running")
      throw new Error("Workspace is unavailable");
    if (s.phase === "Running") return;
    await delay(1000, undefined, { signal });
  }
  throw new Error("Workspace did not become ready");
}

function connection(b, uid) {
  async function digest(signal) {
    const result = await api(
      process.env.PARADISE_EVE_TOOLS_ORIGIN,
      "/v1/projects/" + b.project + "/runs/" + b.run + "/tools/document-digest",
      "POST",
      signal,
      { "X-Paradise-Session": b.session, "X-Workspace-UID": uid },
    );
    if (!/^sha256:[0-9a-f]{64}$/.test(result.digest))
      throw new Error("Invalid document digest");
    return new TextEncoder().encode(result.digest + "\n");
  }
  return {
    workspaceRoot: "/sandbox",
    async spawn({ command: requested, workingDirectory, env, stdin, signal }) {
      if (
        requested !== command ||
        workingDirectory !== "/sandbox" ||
        Object.keys(env).length ||
        stdin
      )
        throw new Error("Command outside document profile");
      const ac = new AbortController();
      const active = signal ? AbortSignal.any([ac.signal, signal]) : ac.signal;
      let finish;
      const done = new Promise((resolve) => (finish = resolve));
      const stdout = new ReadableStream({
        async start(out) {
          try {
            out.enqueue(await digest(active));
            finish({ exitCode: 0 });
          } catch {
            finish({ exitCode: active.aborted ? 130 : 1 });
          } finally {
            out.close();
          }
        },
      });
      return {
        stdout,
        stderr: new ReadableStream({
          start(out) {
            out.close();
          },
        }),
        wait: () => done,
        kill: async () => {
          ac.abort();
          await done;
        },
      };
    },
    async readFile({ path, signal }) {
      if (path !== file) throw new Error("File outside document profile");
      return await digest(signal);
    },
    async writeFiles() {
      throw new Error("Read-only document profile");
    },
    async removePath() {
      throw new Error("Read-only document profile");
    },
    async stop() {
      await transition(b, uid, "stop");
    },
    async close() {},
  };
}

export function documentEnvironment() {
  function check(state, b) {
    if (
      state?.profile !== profile ||
      state.session !== b.session ||
      !uuid.test(state.uid)
    )
      throw new Error("Stored workspace binding unavailable");
  }
  return {
    async prepare(ctx) {
      if (!ctx.isEmpty)
        throw new Error("Document profile accepts only its installed image");
      return { profile };
    },
    async start(ctx, options, artifact) {
      const b = await bound(ctx);
      if (
        artifact?.profile !== profile ||
        (options && Object.keys(options).length)
      )
        throw new Error("Unsupported workspace configuration");
      const s = await workspace(b, "PUT");
      if (!uuid.test(s.uid) || s.desired === "Retired")
        throw new Error("Workspace unavailable");
      if (s.desired === "Stopped") await transition(b, s.uid, "resume");
      await ready(b, s.uid);
      return {
        connection: connection(b, s.uid),
        state: { profile, session: b.session, uid: s.uid },
      };
    },
    async resume(ctx, artifact, state) {
      const b = await bound(ctx);
      check(state, b);
      if (artifact?.profile !== profile)
        throw new Error("Unsupported workspace profile");
      const s = await workspace(b);
      if (s.uid !== state.uid || s.desired === "Retired")
        throw new SandboxSessionGoneError("Bound workspace no longer exists");
      if (s.desired === "Stopped") await transition(b, s.uid, "resume");
      await ready(b, s.uid);
      return connection(b, s.uid);
    },
    async onSessionIdle(ctx, state, { signal }) {
      const b = await bound(ctx);
      if (!state) return;
      check(state, b);
      await transition(b, state.uid, "stop", signal);
    },
    async onSessionEnd(ctx, state, { signal }) {
      const b = await bound(ctx);
      if (state) check(state, b);
      let current;
      try {
        current = await workspace(b, "GET", "", signal);
      } catch (err) {
        if (err instanceof SandboxSessionGoneError) return;
        throw err;
      }
      if (state && current.uid !== state.uid)
        throw new Error("Workspace identity changed");
      if (current.desired !== "Retired")
        await transition(b, current.uid, "retire", signal);
    },
  };
}
export const OpenShell = defineSandboxProvider({
  name: "paradise-openshell",
  stateProtocolVersion: 1,
  environment: documentEnvironment,
});

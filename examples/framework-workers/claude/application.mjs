import { constants } from "node:fs";
import {
  lstat,
  mkdir,
  mkdtemp,
  open,
  readdir,
  readlink,
  rename,
  rm,
  writeFile,
} from "node:fs/promises";
import { createHash, randomUUID } from "node:crypto";
import { basename, dirname, isAbsolute, join } from "node:path";
import {
  createSdkMcpServer,
  query,
  tool,
} from "@anthropic-ai/claude-agent-sdk";

const id =
  /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const maxTranscript = 8 * 1024 * 1024;
const documentTool = "mcp__workspace__document_digest";

async function regularFile(path, maximum) {
  const f = await open(
    path,
    constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK,
  );
  try {
    const st = await f.stat();
    if (!st.isFile() || st.size > maximum)
      throw new Error("Unsupported workspace file");
    const buf = Buffer.alloc(st.size + 1);
    let used = 0;
    while (used < buf.length) {
      const n = await f.read(buf, used, buf.length - used);
      if (!n.bytesRead) break;
      used += n.bytesRead;
    }
    if (used !== st.size) throw new Error("Workspace file changed");
    return buf.subarray(0, used);
  } finally {
    await f.close();
  }
}

// The provider mount is operator-controlled and read-only. Kubernetes rotates
// projected Secrets by atomically replacing ..data inside that mount.
async function providerKey(path) {
  if ((await lstat(path)).isSymbolicLink()) {
    const dir = dirname(path);
    const key = basename(path);
    const revision = await readlink(join(dir, "..data"));
    if (
      (await readlink(path)) !== `..data/${key}` ||
      !/^\.\.[0-9][a-zA-Z0-9_.-]*$/.test(revision) ||
      !(await lstat(join(dir, revision))).isDirectory()
    ) throw new Error("Invalid projected provider key");
    path = join(dir, revision, key);
  }
  return (await regularFile(path, 16384)).toString().trim();
}

export async function configuration(env = process.env) {
  const root = env.PARADISE_CLAUDE_STATE;
  const model = env.PARADISE_CLAUDE_MODEL;
  const budget = Number(env.PARADISE_CLAUDE_MAX_USD);
  if (
    !env.PARADISE_CLAUDE_ORIGIN ||
    !env.PARADISE_CLAUDE_KEY_FILE ||
    !root ||
    !isAbsolute(root) ||
    !/^claude-[a-z0-9-]{1,75}$/.test(model ?? "") ||
    !Number.isFinite(budget) ||
    budget <= 0
  ) {
    throw new Error(
      "Approved Claude provider, model, budget, credential and private session storage are required",
    );
  }
  const origin = new URL(env.PARADISE_CLAUDE_ORIGIN);
  const local = ["127.0.0.1", "[::1]"].includes(origin.hostname);
  const service = /^[a-z0-9-]+\.[a-z0-9-]+\.svc$/.test(origin.hostname);
  if (
    origin.origin !== env.PARADISE_CLAUDE_ORIGIN ||
    !(
      (local && ["https:", "http:"].includes(origin.protocol)) ||
      (service && origin.protocol === "https:")
    )
  ) {
    throw new Error(
      "Configure an explicit loopback or HTTPS project provider gateway",
    );
  }
  if (service && !env.PARADISE_CLAUDE_CA)
    throw new Error("Configure the private provider gateway CA");
  const key = await providerKey(env.PARADISE_CLAUDE_KEY_FILE);
  if (!key || /\s/.test(key))
    throw new Error("Approved provider credential unavailable");
  const rootStat = await lstat(root);
  if (
    !rootStat.isDirectory() ||
    (rootStat.mode & 0o077) !== 0 ||
    rootStat.uid !== process.getuid()
  )
    throw new Error("Session root must be an owner-only directory");
  return {
    root,
    model,
    budget,
    origin: origin.origin,
    key,
    ca: env.PARADISE_CLAUDE_CA,
    document: env.PARADISE_CLAUDE_DOCUMENT,
  };
}

function observe(operation, outcome, start, usage) {
  const row = {
    schema: "paradise.claude-observation/v1",
    operation,
    outcome,
    durationMs: Math.max(0, Math.round(performance.now() - start)),
  };
  for (const [source, field] of [["input_tokens", "inputTokens"], ["output_tokens", "outputTokens"]]) {
    const value = usage?.[source];
    if (Number.isSafeInteger(value) && value >= 0) row[field] = value;
  }
  console.info(JSON.stringify(row));
}

function options(config, directory, stage, session, resume, signal, approve) {
  const server = createSdkMcpServer({
    name: "workspace",
    version: "1",
    tools: [
      tool(
        "document_digest",
        "Read the SHA-256 of the single mounted project document.",
        {},
        async () => {
          const start = performance.now();
          let outcome = "failed";
          try {
            if (!config.document || !(await approve())) {
              outcome = "denied";
              return { content: [{ type: "text", text: "Document access denied." }], isError: true };
            }
            const digest = createHash("sha256")
              .update(await regularFile(config.document, 65536))
              .digest("hex");
            outcome = "completed";
            return { content: [{ type: "text", text: digest }] };
          } finally {
            observe("execute_tool", outcome, start);
          }
        },
        { annotations: { readOnlyHint: true }, alwaysLoad: true },
      ),
    ],
  });
  const abort = new AbortController();
  signal.addEventListener("abort", () => abort.abort(), { once: true });
  if (signal.aborted) abort.abort();
  return {
    cwd: directory,
    model: config.model,
    ...(resume ? { resume: session } : { sessionId: session }),
    persistSession: true,
    abortController: abort,
    maxBudgetUsd: config.budget,
    maxTurns: 3,
    includePartialMessages: true,
    settingSources: [],
    plugins: [],
    tools: [],
    allowedTools: config.document ? [documentTool] : [],
    mcpServers: config.document ? { workspace: server } : {},
    strictMcpConfig: true,
    verbatimPrompts: true,
    permissionMode: "dontAsk",
    systemPrompt:
      "Answer the user concisely. When asked to verify the mounted project document, use only its approved digest tool.",
    env: {
      PATH: "/usr/local/bin:/usr/bin:/bin",
      HOME: stage,
      TMPDIR: stage,
      CLAUDE_CONFIG_DIR: stage,
      ANTHROPIC_API_KEY: config.key,
      ANTHROPIC_BASE_URL: config.origin,
      ANTHROPIC_MODEL: config.model,
      CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: "1",
      DISABLE_TELEMETRY: "1",
      DISABLE_ERROR_REPORTING: "1",
      DISABLE_AUTOUPDATER: "1",
      OTEL_SDK_DISABLED: "true",
      ...(config.ca
        ? { NODE_EXTRA_CA_CERTS: config.ca, SSL_CERT_FILE: config.ca }
        : {}),
    },
  };
}

export async function turn(input, previous, controls) {
  const start = performance.now();
  let outcome = "failed";
  const measurement = {};
  try {
    const result = await runTurn(input, previous, controls, measurement);
    outcome = "completed";
    return result;
  } finally {
    observe("invoke_agent", controls.signal.aborted ? "cancelled" : outcome, start, measurement.usage);
  }
}

async function runTurn(input, previous, controls, measurement) {
  const cfg = await configuration();
  if (typeof input !== "string" || !input || Buffer.byteLength(input) > 8192)
    throw new Error("Invalid text turn");
  const session = previous?.nativeSession ?? randomUUID();
  const prior = previous?.nativeRevision;
  if (!id.test(session) || (previous && !id.test(prior ?? "")))
    throw new Error("Native session checkpoint unavailable");
  const base = join(cfg.root, session);
  if (!previous) await mkdir(base, { mode: 0o700 });
  if (!(await lstat(base)).isDirectory())
    throw new Error("Invalid session directory");
  const directory = join(base, "work");
  await mkdir(directory, { mode: 0o700, recursive: true });
  const stage = await mkdtemp(join(base, ".turn-"));
  const revision = randomUUID();
  let published = false;
  try {
    if (previous) {
      const saved = JSON.parse(
        (
          await regularFile(join(base, prior + ".json"), maxTranscript * 2)
        ).toString(),
      );
      if (
        !/^[a-zA-Z0-9_-]{1,512}$/.test(saved.project) ||
        typeof saved.transcript !== "string"
      )
        throw new Error("Invalid stored native checkpoint");
      const projectDir = join(stage, "projects", saved.project);
      await mkdir(projectDir, { recursive: true, mode: 0o700 });
      await writeFile(
        join(projectDir, session + ".jsonl"),
        Buffer.from(saved.transcript, "base64"),
        { mode: 0o600, flag: "wx" },
      );
    }
    const q = query({
      prompt: input,
      options: options(
        cfg,
        directory,
        stage,
        session,
        !!previous,
        controls.signal,
        controls.approve,
      ),
    });
    let answer;
    let emitted = 0;
    try {
      for await (const message of q) {
        if (
          (message.type === "assistant" && message.error) ||
          (message.type === "system" && message.subtype === "api_retry")
        )
          throw new Error("Approved Claude provider unavailable");
        if (
          message.type === "stream_event" &&
          message.event?.type === "content_block_delta" &&
          message.event.delta?.type === "text_delta"
        ) {
          const delta = message.event.delta.text;
          emitted += Buffer.byteLength(delta);
          if (emitted > 32768)
            throw new Error("Native response exceeded limit");
          controls.emit(delta);
        }
        if (message.type === "result") {
          if (
            message.is_error ||
            message.subtype !== "success" ||
            message.session_id !== session ||
            typeof message.result !== "string" ||
            Buffer.byteLength(message.result) > 32768
          )
            throw new Error(
              "Approved Claude provider did not complete the turn",
            );
          measurement.usage = message.usage;
          answer = message.result;
        }
      }
    } finally {
      q.close();
    }
    if (answer === undefined || controls.signal.aborted)
      throw new Error("Native turn interrupted");
    const projects = await readdir(join(stage, "projects"), {
      withFileTypes: true,
    });
    if (
      projects.length !== 1 ||
      !projects[0].isDirectory() ||
      !/^[a-zA-Z0-9_-]{1,512}$/.test(projects[0].name)
    )
      throw new Error("Native session transcript unavailable");
    const project = projects[0].name;
    const transcript = await regularFile(
      join(stage, "projects", project, session + ".jsonl"),
      maxTranscript,
    );
    if (!transcript.length) throw new Error("Empty native transcript");
    const staged = join(stage, "checkpoint.json");
    await writeFile(
      staged,
      JSON.stringify({ project, transcript: transcript.toString("base64") }),
      { mode: 0o600, flag: "wx" },
    );
    await rename(staged, join(base, revision + ".json"));
    published = true;
    if (!emitted) controls.emit(answer);
    return { value: answer, nativeSession: session, nativeRevision: revision };
  } finally {
    await rm(!previous && !published ? base : stage, {
      recursive: true,
      force: true,
    });
  }
}

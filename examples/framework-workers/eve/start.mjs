import { readFile } from "node:fs/promises";
import { spawn } from "node:child_process";
import { gateway } from "./agent/lib/model.mjs";

const env = process.env;
gateway();
if (
  !env.PARADISE_ISSUER ||
  !env.PARADISE_AUDIENCE ||
  !env.PARADISE_MODEL ||
  !env.PARADISE_MODEL_TOKEN_FILE ||
  !env.PARADISE_EVE_DATABASE_FILE ||
  !/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,62}$/.test(
    env.WORKFLOW_POSTGRES_DEPLOYMENT_ID || "",
  ) ||
  ["postgres", "latest"].includes(env.WORKFLOW_POSTGRES_DEPLOYMENT_ID)
)
  throw new Error(
    "Explicit project, model, database and immutable deployment configuration required",
  );
const dsn = (await readFile(env.PARADISE_EVE_DATABASE_FILE, "utf8")).trim();
const db = new URL(dsn);
if (
  !["postgres:", "postgresql:"].includes(db.protocol) ||
  !db.username ||
  !db.password ||
  db.pathname.length < 2 ||
  !(
    db.hostname === "127.0.0.1" ||
    db.searchParams.get("sslmode") === "verify-full"
  )
)
  throw new Error(
    "Project PostgreSQL database requires verified TLS or loopback",
  );
const port = env.PARADISE_EVE_PORT || "8081";
if (!/^[1-9][0-9]{0,4}$/.test(port) || Number(port) > 65535)
  throw new Error("Invalid Eve listener port");
const task = process.argv[2] || "serve";
if (!["serve", "bootstrap"].includes(task))
  throw new Error("Unknown Eve startup mode");
const args =
  task === "bootstrap"
    ? ["node_modules/@workflow/world-postgres/bin/setup.js"]
    : [
        "node_modules/eve/bin/eve.js",
        "start",
        "--host",
        "0.0.0.0",
        "--port",
        port,
        ...(env.PARADISE_EVE_SCHEDULER === "true" ? [] : ["--no-schedules"]),
      ];
const child = spawn(process.execPath, args, {
  stdio: "inherit",
  env: {
    ...env,
    WORKFLOW_POSTGRES_URL: dsn,
    OTEL_SDK_DISABLED: "true",
    EVE_TRACES_CONTENT: "off",
    EVE_TRACES_ENABLED: "false",
  },
});
for (const sig of ["SIGINT", "SIGTERM"]) process.on(sig, () => child.kill(sig));
child.on("exit", (code) => process.exit(code ?? 1));

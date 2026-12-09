import { defineAgent, defineDynamic } from "eve";
import { projectModel } from "./lib/model.mjs";

export default defineAgent({
  defaultTools: false,
  model: defineDynamic(() => ({
    model: projectModel(),
    modelContextWindowTokens: Number(process.env.PARADISE_MODEL_CONTEXT_TOKENS),
  })),
  experimental: { workflow: { world: "@workflow/world-postgres" } },
});

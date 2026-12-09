import { defineTool } from "eve/tools";
import { always } from "eve/tools/approval";
import { z } from "zod";

export default defineTool({
  description: "Return the SHA-256 digest of the assigned workspace document.",
  inputSchema: z.object({}).strict(),
  approval: always(),
  async execute(_input, ctx) {
    const sandbox = await ctx.getSandbox();
    const digest = (
      await sandbox.readTextFile({ path: "/sandbox/document.sha256" })
    )?.trim();
    if (!digest || !/^sha256:[a-f0-9]{64}$/.test(digest))
      throw new Error("Workspace document unavailable");
    return digest;
  },
});

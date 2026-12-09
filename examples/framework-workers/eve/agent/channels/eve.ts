import { eveChannel } from "eve/channels/eve";
import { oidc, ForbiddenError } from "eve/channels/auth";
import { gateway } from "../lib/model.mjs";

export default eveChannel({
  auth: async (request) => {
    const issuer = process.env.PARADISE_ISSUER;
    const audience = process.env.PARADISE_AUDIENCE;
    if (!issuer || !audience)
      throw new ForbiddenError({ message: "Project identity is unavailable" });
    const principal = await oidc({ issuer, audiences: [audience] })(request);
    if (!principal) return null;
    const authorization = request.headers.get("authorization");
    if (!authorization?.startsWith("Bearer ")) return null;
    const access = await fetch(gateway() + "/models", {
      headers: { Authorization: authorization },
      redirect: "error",
      signal: AbortSignal.timeout(5000),
    });
    await access.body?.cancel();
    if (!access.ok)
      throw new ForbiddenError({ message: "Project run grant required" });
    return principal;
  },
});

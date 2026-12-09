import { readFile } from "node:fs/promises";
import { randomUUID } from "node:crypto";
import { createOpenAICompatible } from "@ai-sdk/openai-compatible";

export function gateway() {
  const raw = process.env.PARADISE_MODEL_GATEWAY;
  const url = new URL(raw);
  if (
    raw !== url.origin + url.pathname ||
    !/^\/v1\/projects\/[a-z0-9-]+\/model\/v1$/.test(url.pathname) ||
    !(
      (url.hostname === "127.0.0.1" &&
        ["http:", "https:"].includes(url.protocol)) ||
      (url.protocol === "https:" &&
        /^[a-z0-9-]+\.[a-z0-9-]+\.svc$/.test(url.hostname))
    )
  )
    throw new Error("Scoped project model gateway required");
  return raw;
}

// The v0.5 gateway supports bounded non-streaming chat. Translate the one
// approved document operation into an Eve tool call and preserve native events.
export function projectModel() {
  const base = gateway(),
    model = process.env.PARADISE_MODEL;
  const window = Number(process.env.PARADISE_MODEL_CONTEXT_TOKENS);
  if (
    !model ||
    !Number.isSafeInteger(window) ||
    window < 256 ||
    !process.env.PARADISE_MODEL_TOKEN_FILE
  )
    throw new Error("Configure model, context window and project credential");
  const provider = createOpenAICompatible({
    name: "paradise",
    baseURL: base,
    includeUsage: true,
    fetch: async (url, init) => {
      if (String(url) !== base + "/chat/completions" || init?.method !== "POST")
        throw new Error("Unsupported model operation");
      const source = JSON.parse(init.body);
      const canDigest = source.tools?.some(
        (t) => t.function?.name === "document_digest",
      );
      const messages = source.messages.map((m) => {
        if (m.role === "tool") {
          if (typeof m.content !== "string")
            throw new Error("Unsupported tool result");
          return {
            role: "user",
            content: "Approved document tool result: " + m.content,
          };
        }
        if (m.role === "assistant" && m.tool_calls?.length && !m.content)
          return { role: "assistant", content: "Requested document digest." };
        if (
          !["system", "user", "assistant"].includes(m.role) ||
          typeof m.content !== "string" ||
          !m.content
        )
          throw new Error("Only plain-text turns are supported");
        return { role: m.role, content: m.content };
      });
      if (canDigest)
        messages.unshift({
          role: "system",
          content:
            "To request the approved document digest, respond only with DOCUMENT_DIGEST. Otherwise answer in plain text.",
        });
      const token = (
        await readFile(process.env.PARADISE_MODEL_TOKEN_FILE, "utf8")
      ).trim();
      if (!token || /\s/.test(token))
        throw new Error("Model credential unavailable");
      const res = await fetch(base + "/chat/completions", {
        method: "POST",
        redirect: "error",
        signal: init.signal,
        headers: {
          Authorization: "Bearer " + token,
          "Content-Type": "application/json",
        },
        body: JSON.stringify({
          model,
          messages,
          max_tokens: Math.min(source.max_tokens ?? 64, 256),
          temperature: 0,
        }),
      });
      if (!res.ok) {
        await res.body?.cancel();
        return new Response("Project model unavailable", {
          status: res.status,
        });
      }
      const result = await res.json();
      const text = result.choices?.[0]?.message?.content;
      if (typeof text !== "string") throw new Error("Invalid model response");
      const tool = canDigest && text.trim() === "DOCUMENT_DIGEST";
      const call = {
        id: "call_" + randomUUID(),
        type: "function",
        function: { name: "document_digest", arguments: "{}" },
      };
      const message = tool
        ? { role: "assistant", content: null, tool_calls: [call] }
        : { role: "assistant", content: text };
      const reason = tool ? "tool_calls" : "stop";
      if (!source.stream)
        return Response.json({
          ...result,
          choices: [{ index: 0, message, finish_reason: reason }],
        });
      const chunk = {
        id: result.id || randomUUID(),
        model,
        created: Math.floor(Date.now() / 1000),
        object: "chat.completion.chunk",
      };
      const delta = tool
        ? { role: "assistant", tool_calls: [{ ...call, index: 0 }] }
        : message;
      const frames = [
        { ...chunk, choices: [{ index: 0, delta, finish_reason: null }] },
        {
          ...chunk,
          choices: [{ index: 0, delta: {}, finish_reason: reason }],
          usage: result.usage,
        },
      ];
      return new Response(
        frames.map((x) => "data: " + JSON.stringify(x) + "\n\n").join("") +
          "data: [DONE]\n\n",
        { headers: { "Content-Type": "text/event-stream" } },
      );
    },
  });
  return provider(model);
}

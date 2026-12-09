import { generateText } from 'ai';
import { createOpenAICompatible } from '@ai-sdk/openai-compatible';
import { readFile } from 'node:fs/promises';
import { z } from 'zod';

const reply = z.strictObject({ value: z.string().max(8192) });

function gateway(): URL {
  const url = new URL(process.env.PARADISE_MODEL_GATEWAY ?? '');
  const cluster = /^[a-z0-9-]+\.[a-z0-9-]+\.svc$/.test(url.hostname);
  const local = url.hostname === '127.0.0.1' || url.hostname === '[::1]';
  if (!(local && ['http:', 'https:'].includes(url.protocol) || cluster && url.protocol === 'https:')
      || url.username || url.password || url.search || url.hash
      || !/^\/v1\/projects\/[a-z0-9-]+\/model\/v1$/.test(url.pathname)) {
    throw new Error('Expected a project gateway on loopback or a TLS cluster service');
  }
  return url;
}

export async function run(value: string, signal: AbortSignal): Promise<string> {
  const base = gateway();
  const token = (await readFile(process.env.PARADISE_MODEL_TOKEN_FILE ?? '', 'utf8')).trim();
  const model = process.env.PARADISE_MODEL;
  if (!model || !token) throw new Error('Model and scoped gateway credential required');
  const provider = createOpenAICompatible({
    name: 'paradise',
    baseURL: base.href,
    apiKey: token,
    fetch: (url, init) => {
      if (String(url) !== base.href + '/chat/completions') throw new Error('Unexpected gateway operation');
      return fetch(url, { ...init, redirect: 'error' });
    },
  });
  const result = await generateText({
    model: provider.chatModel(model), maxRetries: 0, maxOutputTokens: 128, temperature: 0,
    abortSignal: AbortSignal.any([signal, AbortSignal.timeout(90_000)]),
    system: 'Return only a JSON object with one string field named "value".',
    prompt: value,
  });
  return reply.parse(JSON.parse(result.text)).value;
}

import { generateText } from 'ai';
import { createOpenAICompatible } from '@ai-sdk/openai-compatible';
import { readFile } from 'node:fs/promises';
import { z } from 'zod';
import { gateway } from './model-gateway.ts';

const reply = z.strictObject({ value: z.string().max(8192) });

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

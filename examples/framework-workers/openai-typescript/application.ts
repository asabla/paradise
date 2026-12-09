import { Agent, MemorySession, OpenAIChatCompletionsModel, Runner, setTracingDisabled } from '@openai/agents';
import OpenAI from 'openai';
import { readFile } from 'node:fs/promises';
import { z } from 'zod';
import { gateway } from './model-gateway.ts';

setTracingDisabled(true);
const reply = z.strictObject({ value: z.string().max(8192) });

export async function run(value: string, signal: AbortSignal, previous?: string): Promise<string> {
  const base = gateway();
  const token = (await readFile(process.env.PARADISE_MODEL_TOKEN_FILE ?? '', 'utf8')).trim();
  const model = process.env.PARADISE_MODEL;
  if (!model || !token) throw new Error('Model and scoped gateway credential required');
  const provider = new OpenAI({
    apiKey: token, baseURL: base.href, maxRetries: 0, timeout: 90_000,
    fetch: (url, init) => {
      if (String(url) !== base.href + '/chat/completions') throw new Error('Unexpected gateway operation');
      return fetch(url, { ...init, redirect: 'error' });
    },
  });
  const agent = new Agent({
    name: 'paradise', instructions: 'Return only a JSON object with one string field named "value".',
    model: new OpenAIChatCompletionsModel(provider, model), modelSettings: { maxTokens: 128, temperature: 0 },
  });
  const runner = new Runner({ tracingDisabled: true });
  const session = new MemorySession();
  if (previous !== undefined) await session.addItems([{ role: 'assistant', content: previous }]);
  const result = await runner.run(agent, value, { maxTurns: 1, signal, session });
  if (typeof result.finalOutput !== 'string') throw new Error('Expected a text completion');
  return reply.parse(JSON.parse(result.finalOutput)).value;
}

import { spawn } from 'node:child_process';
import { chmod, mkdir, rm } from 'node:fs/promises';
import { createServer, type Socket } from 'node:net';
import { once } from 'node:events';
import { run } from './application.ts';

const directory = '/tmp/paradise-framework';
const path = directory + '/worker.sock';
process.umask(0o077);
await mkdir(directory, { recursive: true, mode: 0o700 });
await rm(path, { force: true });

function serve(socket: Socket) {
  const abort = new AbortController();
  socket.once('close', () => abort.abort());
  socket.once('end', () => abort.abort());
  socket.on('error', () => abort.abort());
  let pending = Buffer.alloc(0);
  let state: 'request' | 'approval' | 'running' = 'request';
  let value: string;
  let previous: string | undefined;
  const send = (payload: object) => socket.write(JSON.stringify(payload) + '\n');
  async function execute() {
    state = 'running';
    try {
      const result = await run(value, abort.signal, previous);
      if (abort.signal.aborted) return;
      send({ type: 'output', data: result });
      send({ type: 'result', data: { value: result, previous } });
    } catch {
      if (!abort.signal.aborted) send({ type: 'failed' });
    } finally {
      socket.end();
    }
  }
  socket.on('data', chunk => {
    pending = Buffer.concat([pending, chunk]);
    if (pending.length > 256 * 1024) return socket.destroy();
    let end: number;
    while ((end = pending.indexOf(10)) >= 0) {
      try {
        const input = JSON.parse(pending.subarray(0, end).toString('utf8'));
        pending = pending.subarray(end + 1);
        if (state === 'approval') {
          if (input.allow !== true) { socket.end(); return; }
        } else if (state === 'request' && input.version === 'paradise.framework/v1' && typeof input.input?.value === 'string') {
          value = input.input.value;
          previous = input.previous?.value;
          if (input.input.requireApproval) { state = 'approval'; send({ type: 'approval' }); continue; }
        } else {
          throw new Error('Invalid worker request');
        }
        void execute();
      } catch {
        send({ type: 'failed' });
        socket.end();
        return;
      }
    }
  });
}
const server = createServer(serve);
server.listen(path);
await once(server, 'listening');
await chmod(path, 0o660);
if (process.argv[2] !== '--worker-only') {
  const host = spawn('/app/runtime', [...process.argv.slice(2), '--framework-socket', path], { stdio: 'inherit' });
  for (const name of ['SIGINT', 'SIGTERM'] as const) {
    process.on(name, () => host.kill(name));
  }
  host.once('exit', code => process.exit(code ?? 1));
  host.once('error', () => process.exit(1));
}

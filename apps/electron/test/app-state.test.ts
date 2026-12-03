import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DaemonClient, memoryPair } from '@handline/client';
import { serveAppState } from '#src/app-state.ts';
import { UpdateFlow } from '#src/update-flow.ts';

/** A fake daemon: answers each call, keeps the app.state params, and can ask the app (a request with a string id). */
function fakeDaemon() {
  const states: unknown[] = [];
  const answers = new Map<string, (r: Record<string, unknown>) => void>();
  let ask: (method: string, params: unknown) => Promise<Record<string, unknown>> = async () => ({});
  const client = new DaemonClient({
    client: 'electron',
    reconnect: false,
    connect: async () => {
      const [c, s] = memoryPair();
      s.onmessage = (m) => {
        const msg = JSON.parse(m);
        if (typeof msg.id === 'string') return answers.get(msg.id)?.(msg);
        if (msg.method === 'app.state') states.push(msg.params);
        s.send(JSON.stringify({ jsonrpc: '2.0', id: msg.id, result: { protocol: 1, min_client: 0 } }));
      };
      let n = 0;
      ask = (method, params) =>
        new Promise((ok) => {
          const id = `d${++n}`;
          answers.set(id, ok);
          s.send(JSON.stringify({ jsonrpc: '2.0', id, method, params }));
        });
      return c;
    },
  });
  return { client, states, ask: (m: string, p: unknown) => ask(m, p) };
}

const settle = () => new Promise((r) => setTimeout(r, 20));

test('the app says its version and ready one at connect and when the ready one changes; it installs only the ready version, after answering', async (t) => {
  const d = fakeDaemon();
  const flow = new UpdateFlow();
  let restarts = 0;
  serveAppState(d.client, { version: '0.42.1', flow });
  await d.client.start();
  await settle();
  flow.ready({ restart: () => restarts++, version: '0.43.0' });
  flow.ready({ restart: () => restarts++, version: '0.43.0' }); // no change: told once
  await settle();
  assert.deepEqual(d.states, [
    { version: '0.42.1', ready: '' },
    { version: '0.42.1', ready: '0.43.0' },
  ]);
  const wrong = await d.ask('app.update', { version: '0.44.0' });
  assert.match(String((wrong.error as { message: string }).message), /0\.44\.0 is not the version ready here \(0\.43\.0\)/);
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const right = await d.ask('app.update', { version: '0.43.0' });
  assert.deepEqual(right.result, {});
  assert.equal(restarts, 0, 'the answer goes before the restart');
  t.mock.timers.tick(1000);
  assert.equal(restarts, 1);
  const unknown = await d.ask('app.other', {});
  assert.equal((unknown.error as { data: { code: string } }).data.code, 'not_found');
  d.client.close();
});

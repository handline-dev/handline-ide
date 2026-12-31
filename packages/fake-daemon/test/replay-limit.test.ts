import { test } from 'node:test';
import assert from 'node:assert/strict';
import { memoryPair } from '@handline/client';
import { FakeDaemon } from '#src/daemon.ts';
import { setup, until } from '#src/helpers.ts';

const A = 'handline.term-build'; // local-ref-ok: the fake's seeded agent

/** Subscribes, misses events while dropped, reconnects, and reports what the resume sent. */
async function resume(missed: number, opts: { unrelated?: number; agent?: string } = {}) {
  const { client, daemon, net } = setup();
  await client.start();
  await client.subscribe(['agents']);
  const gaps: { reason: string; cursor: number }[] = [];
  const got: string[] = [];
  client.onGap((g) => gaps.push(g));
  client.onEvent((e) => got.push(e.type));
  net.down = true;
  daemon.dropConnections();
  await until(() => client.state === 'reconnecting', 'drop');
  for (let i = 0; i < (opts.unrelated ?? 0); i++) daemon.emit('nodes', 'nodes.changed');
  for (let i = 0; i < missed; i++) daemon.emit('agents', 'agent.detail', { agent: A });
  const head = daemon.log.head;
  net.down = false;
  await until(() => client.state === 'open', 'reconnect');
  daemon.emit('agents', 'agent.removed');
  await until(() => got.includes('agent.removed'), 'the stream continues');
  client.close();
  return { gaps, replayed: got.indexOf('agent.removed'), head };
}

test('a resume 500 events behind is replayed, unrelated topics not counted', async () => {
  const { gaps, replayed } = await resume(500, { unrelated: 100 });
  assert.deepEqual(gaps, []);
  assert.equal(replayed, 500);
});

test('a resume 501 events behind gets a gap instead of a replay', async () => {
  const { gaps, replayed, head } = await resume(501);
  assert.deepEqual(gaps, [{ reason: 'retention', cursor: head }]);
  assert.equal(replayed, 0);
});

test("a subscribe naming an agent counts that agent's events and those of no agent", async () => {
  const daemon = new FakeDaemon();
  const [app, served] = memoryPair();
  daemon.accept(served, {});
  const sent: { id?: number; method?: string; params?: { agent?: string | null } }[] = [];
  app.onmessage = (line) => sent.push(JSON.parse(line));
  const since = daemon.log.head;
  for (let i = 0; i < 101; i++) daemon.emit('agents', 'agent.detail', { agent: 'handline.auditor' }); // local-ref-ok: another seeded agent
  for (let i = 0; i < 499; i++) daemon.emit('agents', 'agent.detail', { agent: A });
  daemon.emit('agents', 'agent.detail');
  const call = (id: number, method: string, params: object) => app.send(JSON.stringify({ jsonrpc: '2.0', id, method, params }));
  call(1, 'hello', { protocol: 1, client: 'web-test' });
  call(2, 'subscribe', { topics: ['agents'], since, agent: A });
  await until(() => sent.filter((m) => m.method === 'event').length === 500, 'the replay');
  assert.equal(
    sent.some((m) => m.method === 'gap'),
    false,
  );
});

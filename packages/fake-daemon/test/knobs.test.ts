import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type ChatMessage, type Event, type RpcError } from '@handline/client';
import { setup, until } from '#src/helpers.ts';

const ARCH = 'handline.architect';

test('latency delays every call after hello, and clear puts it back', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.knobs.latency(120);
  const t0 = Date.now();
  await client.call('agents.list', {});
  assert.ok(Date.now() - t0 >= 110, `took ${Date.now() - t0} ms`);
  daemon.knobs.clear();
  const t1 = Date.now();
  await client.call('agents.list', {});
  assert.ok(Date.now() - t1 < 100);
  client.close();
});

test('the handshake is never delayed, so a client can connect while the daemon is slow', async () => {
  const { client, daemon } = setup();
  daemon.knobs.latency(2000);
  const t0 = Date.now();
  await client.start();
  assert.ok(Date.now() - t0 < 500);
  client.close();
});

test('refuse answers with the gate, reason and hint given, until cleared', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.knobs.refuse({ method: 'agent.get', gate: 'wall', reason: 'the usage limit is hit', hint: 'wait for the reset' });
  for (let i = 0; i < 2; i++)
    await assert.rejects(
      client.call('agent.get', { agent: ARCH }),
      (e: RpcError) =>
        e.code === 'refused' && e.gate === 'wall' && e.reason === 'the usage limit is hit' && e.hint === 'wait for the reset',
    );
  daemon.knobs.clear();
  assert.equal((await client.call('agent.get', { agent: ARCH })).key, ARCH);
  client.close();
});

test('refuse with a count lets the next call through, and only the named method is refused', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.knobs.refuse({ method: 'agents.list', gate: 'state', reason: 'no', hint: undefined, times: 1 });
  await assert.rejects(client.call('agents.list', {}), (e: RpcError) => e.gate === 'state');
  assert.equal((await client.call('agents.list', {})).agents.length, 3);
  daemon.knobs.refuse({ method: 'agents.list', gate: 'state', reason: 'no' });
  assert.equal((await client.call('agent.get', { agent: ARCH })).key, ARCH);
  client.close();
});

test('chat: a page gives messages oldest first with a flag for more, the items and the working line', async () => {
  const { client } = setup();
  await client.start();
  const m = await client.call('chat.page', { agent: ARCH });
  const times = m.messages.map((x) => x.at);
  assert.ok(times.length >= 2);
  assert.deepEqual(times, [...times].sort());
  assert.equal((await client.call('chat.page', { agent: ARCH, limit: 1 })).more, true);
  assert.ok(m.items.length >= 3);
  assert.equal(m.working.turn_running, false);
  client.close();
});

test('chat: a send lands one step at a time on the chat topic', async () => {
  const { client, daemon } = setup();
  await client.start();
  await client.subscribe(['chat']);
  const seen: string[] = [];
  client.onEvent((e: Event) => {
    const { message } = e.data as { message?: ChatMessage };
    if (e.type === 'chat.line' && message) seen.push(message.landing);
  });
  const { request } = await client.call('chat.send', { agent: ARCH, body: 'hi' });
  daemon.settle();
  await until(() => seen.includes('delivered'), 'the landing');
  assert.deepEqual(seen, ['queued', 'typed', 'delivered']);
  assert.ok(request > 0);
  client.close();
});

test('a daemon started without chat does not list or serve the chat methods', async () => {
  const { client } = setup({ daemon: { chat: false } });
  const h = await client.start();
  assert.ok(!h.methods.some((m) => m.name.startsWith('chat.')));
  await assert.rejects(client.call('chat.page', { agent: ARCH }), (e: RpcError) => e.gate === 'unsupported');
  client.close();
});

test('settleSecondOn does the second call, then refuses it as settled on iPhone', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.knobs.settleSecondOn(['agent.get']);
  await client.call('agent.get', { agent: ARCH });
  await assert.rejects(
    client.call('agent.get', { agent: ARCH }),
    (e: RpcError) => e.code === 'refused' && e.gate === 'settled' && e.reason === 'Already rejected on iPhone',
  );
  await client.call('agent.get', { agent: ARCH });
  client.close();
});

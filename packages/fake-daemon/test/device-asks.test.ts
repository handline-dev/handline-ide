import assert from 'node:assert/strict';
import { createHash, randomBytes } from 'node:crypto';
import { test } from 'node:test';
import { memoryPair } from '@handline/client';
import type { Event } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { second, setup, until } from '#src/helpers.ts';

function applicant(daemon: FakeDaemon) {
  const [client, server] = memoryPair();
  daemon.accept(server, { role: 'anonymous', network: true, door: 'relay' });
  let serial = 0;
  const calls = new Map<number, (packet: { result: unknown }) => void>();
  client.onmessage = (wire) => {
    const packet = JSON.parse(wire) as { id: number; result: unknown };
    calls.get(packet.id)?.(packet);
    calls.delete(packet.id);
  };
  return {
    close: () => client.close(),
    call: (method: string, params: Record<string, unknown>) =>
      new Promise<unknown>((resolve) => {
        const id = ++serial;
        calls.set(id, (packet) => resolve(packet.result));
        client.send(JSON.stringify({ jsonrpc: '2.0', id, method, params }));
      }),
  };
}

test('fake Mac approval is visible only to the person who can decide it', async (t) => {
  const { daemon, client: owner, net } = setup();
  const other = second(daemon, net, { role: 'member', person: 'p2' });
  const newcomer = applicant(daemon);
  t.after(() => {
    newcomer.close();
    owner.close();
    other.close();
  });
  const seen: Event[] = [];
  const otherSaw: Event[] = [];
  owner.onEvent((event) => seen.push(event));
  other.onEvent((event) => otherSaw.push(event));
  await Promise.all([owner.start(), other.start()]);
  await Promise.all([owner.subscribe(['device_asks']), other.subscribe(['device_asks'])]);
  const nonce = randomBytes(32);
  const commitment = createHash('sha256').update(nonce).digest('base64url');
  const begun = (await newcomer.call('device.ask', { name: 'New Mac', node: 'new-mac', commitment, request_id: 'ask' })) as {
    ask: string;
    challenge: string;
  };
  assert.deepEqual(await owner.call('device.asks', {}), { asks: [] });
  assert.deepEqual(
    await newcomer.call('device.ask_reveal', {
      ...begun,
      nonce: nonce.toString('base64url'),
      request_id: 'reveal',
    }),
    { accepted: true },
  );
  await until(() => seen.some((event) => event.type === 'device.ask_changed'), 'the person’s approval event');
  const pending = await owner.call('device.asks', {});
  assert.equal(pending.asks[0]?.id, begun.ask);
  assert.match(pending.asks[0]?.code ?? '', /^\d{6}$/);
  assert.deepEqual(await other.call('device.asks', {}), { asks: [] });
  assert.deepEqual(otherSaw, []);
  const outcome = newcomer.call('device.ask_wait', { ask: begun.ask });
  await owner.call('device.ask_decide', { ask: begun.ask, approve: false });
  assert.deepEqual(await outcome, { state: 'refused' });
  assert.deepEqual(await owner.call('device.asks', {}), { asks: [] });
});

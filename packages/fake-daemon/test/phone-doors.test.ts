import { test } from 'node:test';
import assert from 'node:assert/strict';
import { memoryPair } from '@handline/client';
import { FakeDaemon } from '#src/daemon.ts';
import { until } from '#src/helpers.ts';
import { moveDoors } from '#src/phonedoors.ts';

type Message = { id?: number; method?: string; params?: unknown; result?: Record<string, unknown> };

function connect(daemon: FakeDaemon, from: 'network' | 'local') {
  const [client, server] = memoryPair();
  if (from === 'network') daemon.acceptNetwork(server);
  else daemon.accept(server);
  const got: Message[] = [];
  client.onmessage = (m) => got.push(JSON.parse(m) as Message);
  let id = 0;
  const call = async (method: string, params: object) => {
    const sent = ++id;
    client.send(JSON.stringify({ jsonrpc: '2.0', id: sent, method, params }));
    await until(() => got.some((m) => m.id === sent));
    const reply = got.find((m) => m.id === sent)!;
    assert.ok(reply.result, JSON.stringify(reply));
    return reply.result;
  };
  return { call, doors: () => got.filter((m) => m.method === 'master_door').map((m) => m.params) };
}

async function pairedAs(daemon: FakeDaemon, kind: string) {
  const redeem = { code: daemon.issueCode(), name: kind, kind, request_id: kind };
  const { token } = await connect(daemon, 'network').call('device.redeem', redeem);
  const device = connect(daemon, 'network');
  await device.call('hello', { client: kind, protocol: 1, token });
  return device;
}

test("a phone is told the main computer's doors after its hello, and again only when they change", async () => {
  const daemon = new FakeDaemon();
  const founder = connect(daemon, 'local');
  await founder.call('hello', { client: 'electron', protocol: 1 });
  const phone = await pairedAs(daemon, 'ios');
  const web = await pairedAs(daemon, 'web');
  await until(() => phone.doors().length === 1);
  assert.deepEqual(phone.doors(), [{ addrs: ['mac.tail1.ts.net:7443'], fp: '' }]);

  const moved = { addrs: ['10.0.0.9:7443'], fp: 'a'.repeat(64) };
  moveDoors(daemon, moved);
  await until(() => phone.doors().length === 2);
  assert.deepEqual(phone.doors()[1], moved);

  moveDoors(daemon, moved);
  moveDoors(daemon, { addrs: [], fp: '' });
  await phone.call('agents.list', {});
  assert.equal(phone.doors().length, 2);
  assert.deepEqual([web.doors(), founder.doors()], [[], []]);
});

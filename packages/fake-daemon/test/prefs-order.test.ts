import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

const isBad = (e: RpcError) => e.code === 'bad_request' && e.data?.field === 'changes.nav.order';

test('nav.order is stored whole, refuses a name twice or no agent, and loses a retired agent', async () => {
  const { client, daemon } = setup();
  await client.start();
  const order = async () => (await client.call('prefs.get', {})).nav.order;
  assert.deepEqual(await order(), []);
  const set = (names: string[], id: string) => client.call('prefs.set', { changes: { nav: { order: names } }, request_id: id });
  await set(['handline.term-build', 'handline.auditor'], 'ord-1');
  assert.deepEqual(await order(), ['handline.term-build', 'handline.auditor']);
  await assert.rejects(set(['handline.auditor', 'handline.auditor'], 'ord-2'), isBad);
  await assert.rejects(set(['no-such-agent'], 'ord-3'), isBad);
  await assert.rejects(set('handline.auditor' as never, 'ord-4'), isBad);
  assert.deepEqual(await order(), ['handline.term-build', 'handline.auditor']);
  daemon.sessions.get('handline.auditor')!.open = false;
  await client.call('agent.retire', { agent: 'handline.auditor', request_id: 'ord-5' });
  assert.deepEqual(await order(), ['handline.term-build']);
  client.close();
});

test('nav.folded is stored whole and refuses a workspace key twice', async () => {
  const { client } = setup();
  await client.start();
  const folded = async () => (await client.call('prefs.get', {})).nav.folded;
  assert.deepEqual(await folded(), []);
  const set = (keys: string[], id: string) => client.call('prefs.set', { changes: { nav: { folded: keys } }, request_id: id });
  await set(['w2', 'w1'], 'fold-1');
  assert.deepEqual(await folded(), ['w2', 'w1']);
  await assert.rejects(set(['w1', 'w1'], 'fold-2'), (e: RpcError) => e.data?.field === 'changes.nav.folded');
  assert.deepEqual(await folded(), ['w2', 'w1']);
  client.close();
});

test('nav.later takes a task, comment or machine item and refuses a prompt, a proposal or a macOS ask, as the daemon does', async () => {
  const { client } = setup();
  await client.start();
  const later = (key: string, id: string) =>
    client.call('prefs.set', { changes: { nav: { later: { [key]: { until: '2026-11-02T09:00:00Z' } } } }, request_id: id });
  await later('comment:9', 'lat-1');
  assert.deepEqual(Object.keys((await client.call('prefs.get', {})).nav.later ?? {}), ['comment:9']);
  for (const [i, key] of ['macos:1', 'prompt:p1', 'proposal:2', 'task:'].entries())
    await assert.rejects(later(key, `lat-bad-${i}`), (e: RpcError) => e.code === 'bad_request' && e.data?.field === 'changes.nav.later');
  client.close();
});

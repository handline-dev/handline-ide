import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

const STATES = [
  ['limit-relay', true, null, true, 'relay'],
  ['limit-cellular', false, 'cellular', true, 'cellular'],
  ['limit-cellular-off', false, 'cellular', false, undefined],
  ['limit-low-data', false, 'low_data', true, 'cellular'],
  ['limit-relay-cellular', true, 'cellular', true, 'relay'],
] as const;

test('each limited state of a Mac has a seed, on its node row, its setting and the copy it keeps', async () => {
  for (const [seed, relayed, metered, limit, why] of STATES) {
    const { client, daemon } = setup();
    applySeeds(daemon, seed);
    await client.start();
    const node = (await client.call('node.status', {})).nodes.find((n) => n.id === 'n-d-air')!;
    assert.deepEqual([node.relayed, node.metered, node.cellular_limit], [relayed, metered, limit], seed);
    const settings = (await client.call('settings.list', { device: 'n-d-air' })).settings;
    assert.equal(settings.find((i) => i.key === 'cellular_limit')?.value, limit, seed);
    const copy = (await client.call('data.status', {})).chats.find((c) => c.node === 'n-d-air')!;
    assert.equal(copy.why ?? undefined, why, seed);
    client.close();
  }
});

test('setting.set turns the limit off and a reset turns it on, and the paused copy follows', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'limit-cellular');
  await client.start();
  const state = async () => {
    const node = (await client.call('node.status', {})).nodes.find((n) => n.id === 'n-d-air')!;
    const copy = (await client.call('data.status', {})).chats.find((c) => c.node === 'n-d-air')!;
    return [node.cellular_limit, copy.why ?? null];
  };
  await client.call('setting.set', { key: 'cellular_limit', device: 'n-d-air', value: false, request_id: 'off' });
  assert.deepEqual(await state(), [false, null]);
  await client.call('setting.set', { key: 'cellular_limit', device: 'n-d-air', reset: true, request_id: 'on' });
  assert.deepEqual(await state(), [true, 'cellular']);
  client.close();
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { LOOKS } from '@handline/contract';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

const AUD = 'handline.auditor'; // local-ref-ok, the seats-busy seed's agent

test('agents.list gives each agent its own look and a seat the look of its agent; setting.set and agent.set change it in range, a reset gives one again', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'seats-busy');
  await client.start();
  const looks = async () => new Map((await client.call('agents.list', {})).agents.map((a) => [a.key, a.look]));
  const first = await looks();
  const own = [...first].filter(([k]) => k !== 'a5' && k !== 'a6').map(([, l]) => l);
  assert.equal(new Set(own).size, own.length);
  assert.ok(own.every((l) => Number.isInteger(l) && l! >= 0 && l! < LOOKS.count));
  assert.deepEqual([first.get('a5'), first.get('a6')], [first.get(AUD), first.get(AUD)]);

  const row = async () => (await client.call('settings.list', { agent: AUD })).settings.find((i) => i.key === 'look')!;
  assert.deepEqual([(await row()).kind, (await row()).group, (await row()).max], ['int', 'General', LOOKS.count - 1]);
  await assert.rejects(client.call('setting.set', { key: 'look', agent: AUD, value: LOOKS.count, request_id: 'l1' }));
  await client.call('setting.set', { key: 'look', agent: AUD, value: LOOKS.count - 1, request_id: 'l2' });
  assert.deepEqual([(await row()).value, (await row()).differs], [LOOKS.count - 1, true]);
  assert.equal((await looks()).get('a5'), LOOKS.count - 1);
  await client.call('setting.set', { key: 'look', agent: AUD, reset: true, request_id: 'l3' });
  assert.deepEqual([(await row()).value, (await row()).differs], [null, false]);
  assert.equal(typeof (await looks()).get(AUD), 'number');

  await client.call('agent.set', { agent: AUD, values: { look: '3' }, request_id: 'l4' } as never);
  assert.equal((await looks()).get(AUD), 3);
  await assert.rejects(client.call('agent.set', { agent: AUD, values: { look: String(LOOKS.count) }, request_id: 'l5' } as never));
  client.close();
});

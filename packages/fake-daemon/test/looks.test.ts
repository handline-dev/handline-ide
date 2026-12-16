import { test } from 'node:test';
import assert from 'node:assert/strict';
import { LOOKS } from '@handline/contract';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

const AUD = 'handline.auditor'; // local-ref-ok, the seats-busy seed's agent

test('agents.list gives each agent its own look and a seat the look of its agent; setting.set changes it to one there is, a reset gives one again', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'seats-busy');
  await client.start();
  const looks = async () => new Map((await client.call('agents.list', {})).agents.map((a) => [a.key, a.look]));
  const first = await looks();
  const own = [...first].filter(([k]) => k !== 'a5' && k !== 'a6').map(([, l]) => l?.head);
  assert.equal(new Set(own).size, own.length);
  assert.ok([...first.values()].every((l) => LOOKS.people.some((p) => p.head === l?.head && p.top === l.top && p.bottom === l.bottom)));
  assert.deepEqual([first.get('a5'), first.get('a6')], [first.get(AUD), first.get(AUD)]);

  const row = async () => (await client.call('settings.list', { agent: AUD })).settings.find((i) => i.key === 'look')!;
  assert.deepEqual([(await row()).kind, (await row()).group], ['text', 'General']);
  await assert.rejects(client.call('setting.set', { key: 'look', agent: AUD, value: 'nobody/teal/navy', request_id: 'l1' }));
  await client.call('setting.set', { key: 'look', agent: AUD, value: 'beanie/teal/navy', request_id: 'l2' });
  assert.deepEqual([(await row()).value, (await row()).differs], ['beanie/teal/navy', true]);
  assert.deepEqual((await looks()).get('a5'), { head: 'beanie', top: 'teal', bottom: 'navy' });
  await client.call('setting.set', { key: 'look', agent: AUD, reset: true, request_id: 'l3' });
  assert.deepEqual([(await row()).value, (await row()).differs], [null, false]);
  assert.ok((await looks()).get(AUD)?.head);

  await client.call('setting.set', { key: 'look', agent: AUD, value: 'hood/red/tan', request_id: 'l4' });
  assert.deepEqual((await looks()).get(AUD), { head: 'hood', top: 'red', bottom: 'tan' });
  await assert.rejects(client.call('setting.set', { key: 'look', agent: AUD, value: 'hood/red', request_id: 'l5' }));
  await client.call('setting.set', { key: 'look', agent: AUD, value: 'hood/red/tan/hoodie', request_id: 'l6' });
  assert.deepEqual((await looks()).get(AUD), { head: 'hood', top: 'red', bottom: 'tan', kind: 'hoodie' });
  await assert.rejects(client.call('setting.set', { key: 'look', agent: AUD, value: 'hood/red/tan/sweater', request_id: 'l7' }));
  await client.call('setting.set', { key: 'look', agent: AUD, value: 'hood/sun/tan/vest/fair', request_id: 'l8' });
  assert.deepEqual((await looks()).get(AUD), { head: 'hood', top: 'sun', bottom: 'tan', kind: 'vest', skin: 'fair' });
  client.close();
});

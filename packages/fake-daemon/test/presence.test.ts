import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applySeeds } from '#src/seeds.ts';
import { second, setup } from '#src/helpers.ts';

test("presence.office moves the owner's office to the newest report, tells people.changed on a move, and goes with its connection", async () => {
  const s = setup({ client: 'boss' });
  applySeeds(s.daemon, 'devices'); // a second workspace
  await s.client.start();
  const told: string[] = [];
  s.client.onEvent((e) => told.push(e.type));
  await s.client.subscribe(['people']);
  const [a, b] = (await s.client.call('workspaces.list', {})).workspaces.map((w) => w.key);
  const office = async () => (await s.client.call('people.list', {})).people.find((p) => p.key === 'human')?.office;

  await s.client.call('presence.office', { workspace: a, request_id: 'o1' });
  await s.client.call('presence.office', { workspace: a, request_id: 'o2' });
  assert.equal(await office(), a);
  assert.deepEqual(told, ['people.changed']);

  const other = second(s.daemon, s.net, { client: 'web-pc' });
  await other.start();
  await other.call('presence.office', { workspace: b, request_id: 'o3' });
  assert.equal(await office(), b);
  other.close();
  assert.equal(await office(), a);

  await assert.rejects(s.client.call('presence.office', { workspace: 'w999', request_id: 'o4' }), { code: 'not_found' });
  await s.client.call('presence.office', { workspace: null, request_id: 'o5' });
  assert.equal(await office(), null);
  s.client.close();
});

test('the people seed has one here in an office with a task waiting each way, and one here on a phone', async () => {
  const s = setup({ client: 'boss' });
  applySeeds(s.daemon, 'people');
  await s.client.start();
  const { people } = await s.client.call('people.list', {});
  const { workspaces } = await s.client.call('workspaces.list', {});
  const of = (name: string) => people.find((p) => p.display_name === name);
  const mina = of('Mina Lee');
  assert.equal(mina?.here, true);
  assert.equal(workspaces.find((w) => w.key === mina?.office)?.name, 'handline');
  assert.deepEqual(mina?.waits, { on_you: 1, on_them: 1 });
  assert.deepEqual([of('Sam Cho')?.here, of('Sam Cho')?.office], [true, 'phone']);
  s.client.close();
});

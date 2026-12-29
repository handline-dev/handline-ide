import { test } from 'node:test';
import assert from 'node:assert/strict';
import { holdPlaced } from '#src/heldon.ts';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';
import { OWNER } from '#src/names.ts';

const MINA_NODE = 'n-d-share-mina';
const SITE = 'handline.architect'; // local-ref-ok: a fixture agent name

async function sharing() {
  const s = setup();
  applySeeds(s.daemon, 'sharing');
  s.daemon.spaces.putOn('handline', MINA_NODE);
  holdPlaced(s.daemon);
  await s.client.start();
  return s;
}
const minaKey = (d: ReturnType<typeof setup>['daemon']) => d.people.list().people.find((p) => p.display_name === 'Mina Lee')!.key;

test('a session on a machine that stops sharing is listed, held_on says so, and the owner takes it back', async () => {
  const { daemon, client } = await sharing();
  const rows = async () => (await client.call('node.status', {})).nodes.find((n) => n.id === MINA_NODE)?.unshared_sessions;
  assert.deepEqual(await rows(), [], 'shared with the team: nothing is left');
  daemon.admin.shares.set({ key: 'share', node: MINA_NODE }, 'off', minaKey(daemon));
  const left = await rows();
  assert.equal(left?.length, 3, "every agent of the workspace on Mina's machine");
  assert.ok(left?.every((u) => u.person === OWNER && typeof u.since === 'number'));
  assert.ok(left?.some((u) => u.agent === SITE));
  holdPlaced(daemon);
  assert.equal((await client.call('agent.get', { agent: SITE })).held_on?.unshared, true);
  assert.deepEqual(await client.call('node.sessions.stop', { node: MINA_NODE, agents: [SITE], request_id: 'r1' }), { taken: [SITE] });
  assert.deepEqual((await rows())?.map((u) => u.agent).includes(SITE), false);
  assert.equal((await client.call('agent.get', { agent: SITE })).held_on, null);
  assert.deepEqual(
    await client.call('node.sessions.stop', { node: MINA_NODE, agents: [SITE], request_id: 'r2' }),
    { taken: [] },
    'already ended: not listed',
  );
  client.close();
});

test('a session on a machine that still shares is refused, and the main computer judges its sessions the same way', async () => {
  const { daemon, client } = await sharing();
  await assert.rejects(client.call('node.sessions.stop', { node: MINA_NODE, agents: [SITE], request_id: 'r1' }), /still shares/);
  daemon.admin.shares.set({ key: 'share', node: MINA_NODE }, 'off', minaKey(daemon));
  await assert.rejects(client.call('node.sessions.stop', { node: 'm-fake', agents: ['nobody.here'], request_id: 'r2' }), /still shares/);
  assert.deepEqual(await client.call('node.sessions.stop', { node: MINA_NODE, agents: ['nobody.here'], request_id: 'r3' }), { taken: [] });
  client.close();
});

test('node.unshared_preview lists what a Share not yet written would leave, and changes nothing', async () => {
  const { client } = await sharing();
  const preview = async (share: 'off' | 'team' | 'people', people?: string[]) =>
    (await client.call('node.unshared_preview', { node: MINA_NODE, share, ...(people ? { share_with: people } : {}) })).sessions;
  assert.deepEqual(await preview('team'), [], 'the whole team: nothing is left');
  assert.equal((await preview('off')).length, 3, "off leaves every agent of the workspace on Mina's machine");
  assert.equal((await preview('people', [])).length, 3, 'nobody named leaves them too');
  assert.deepEqual(await preview('people', [OWNER]), [], 'the person they run for is still named');
  const rows = (await client.call('node.status', {})).nodes.find((n) => n.id === MINA_NODE)?.unshared_sessions;
  assert.deepEqual(rows, [], 'the Share in force is as it was');
  await assert.rejects(client.call('node.unshared_preview', { node: MINA_NODE, share: 'all' as 'off' }), /one of off, team, people/);
  client.close();
});

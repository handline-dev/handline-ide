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

test('a session on a machine that still shares is refused, and so is a stop on the main computer', async () => {
  const { daemon, client } = await sharing();
  await assert.rejects(client.call('node.sessions.stop', { node: MINA_NODE, agents: [SITE], request_id: 'r1' }), /still shares/);
  daemon.admin.shares.set({ key: 'share', node: MINA_NODE }, 'off', minaKey(daemon));
  await assert.rejects(client.call('node.sessions.stop', { node: 'm-fake', agents: [SITE], request_id: 'r2' }), /main computer/);
  assert.deepEqual(await client.call('node.sessions.stop', { node: MINA_NODE, agents: ['nobody.here'], request_id: 'r3' }), { taken: [] });
  client.close();
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { holdPlaced } from '#src/heldon.ts';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

const DOCS = 'site.docs';
const ARCH = 'handline.architect';

test("held_on names the lent machine an agent's workspace is on, and since when it is silent", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.spaces.putOn('handline', 'n-d-mini'); // on old-mini, offline
  holdPlaced(daemon);
  await client.start();
  const held = async (agent: string) => (await client.call('agent.get', { agent })).held_on;
  assert.deepEqual(await held(DOCS), { node: 'n-d-studio', machine: 'Studio', silent_since: null, unshared: false });
  const mini = await held(ARCH);
  assert.deepEqual([mini?.machine, typeof mini?.silent_since], ['old-mini', 'number']);
  client.close();
});

test("a lent machine's blockers name the agents whose workspace is on it", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.admin.lend({ id: 'd-old', name: 'Old MacBook', kind: 'mac', on: true, lent: { version: '0.41.0' } });
  await client.start();
  const blockers = async (name: string) => (await client.call('node.status', {})).nodes.find((n) => n.name === name)?.blockers ?? [];
  assert.deepEqual(
    (await blockers('Studio')).map((b) => [b.kind, b.agents, b.all]),
    [['account', [DOCS], false]],
  );
  assert.deepEqual(await blockers('Old MacBook'), [], 'on another build, but no workspace is there');
  daemon.spaces.putOn('handline', 'n-d-old');
  assert.equal((await blockers('Old MacBook'))[0]?.agents?.length, 3);
  const ws = (await client.call('workspaces.list', {})).workspaces;
  assert.deepEqual(ws.map((w) => [w.name, w.machine]).sort(), [
    ['handline', 'n-d-old'],
    ['site', 'n-d-studio'],
  ]);
  client.close();
});

test("a lent machine's node.status row carries mem_pct: a number while online, null offline, the seed's when it sets one", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.admin.lend({ id: 'd-full', name: 'full', kind: 'mac', on: true, lent: { mem_pct: 97 } });
  await client.start();
  const rows = (await client.call('node.status', {})).nodes;
  const mem = (name: string) => rows.find((n) => n.name === name)?.mem_pct;
  assert.equal(typeof mem('Studio'), 'number');
  assert.equal(typeof mem('Air'), 'number', 'Off but online');
  assert.equal(mem('old-mini'), null, 'On but offline');
  assert.equal(mem('full'), 97);
  client.close();
});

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
  assert.deepEqual(await held(DOCS), { node: 'n-d-studio', machine: 'Studio', silent_since: null });
  const mini = await held(ARCH);
  assert.deepEqual([mini?.machine, typeof mini?.silent_since], ['old-mini', 'number']);
  client.close();
});

test("a lent machine's node.status row lists lacks only for agents whose workspace is on it, its name first", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  await client.start();
  const rows = (await client.call('node.status', {})).nodes;
  const lacks = (name: string) => rows.find((n) => n.name === name)?.lacks;
  assert.deepEqual(lacks('Studio'), [{ agent: DOCS, why: 'Studio: none of its accounts can start there' }]);
  assert.deepEqual(lacks('MacBook'), [], 'on another build, but no workspace is there');
  daemon.spaces.putOn('handline', 'n-d-mini');
  const mini = (await client.call('node.status', {})).nodes.find((n) => n.name === 'old-mini')?.lacks ?? [];
  assert.deepEqual(new Set(mini.map((l) => l.why)), new Set(['old-mini is offline']));
  assert.equal(mini.length, 3);
  const ws = (await client.call('workspaces.list', {})).workspaces;
  assert.deepEqual(ws.map((w) => [w.name, w.machine]).sort(), [
    ['handline', 'n-d-mini'],
    ['site', 'n-d-studio'],
  ]);
  client.close();
});

test("a lent machine's node.status row carries mem_pct: a number when On and online, null when Off or offline, the seed's when it sets one", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.admin.lend({ id: 'd-full', name: 'full', kind: 'mac', on: true, lent: { mem_pct: 97 } });
  await client.start();
  const rows = (await client.call('node.status', {})).nodes;
  const mem = (name: string) => rows.find((n) => n.name === name)?.mem_pct;
  assert.equal(typeof mem('Studio'), 'number');
  assert.equal(mem('Air'), null);
  assert.equal(mem('old-mini'), null, 'On but offline');
  assert.equal(mem('full'), 97);
  client.close();
});

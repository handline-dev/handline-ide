import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { holdPlaced } from '#src/heldon.ts';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

const DOCS = 'site.docs';
const ARCH = 'handline.architect';

test("held_on names the lent machine an agent's workspace is on, and agent.restart_here drops its session only while that machine is silent", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.spaces.putOn('handline', 'n-d-mini'); // on old-mini, offline
  holdPlaced(daemon);
  await client.start();
  const held = async (agent: string) => (await client.call('agent.get', { agent })).held_on;
  assert.deepEqual(await held(DOCS), { node: 'n-d-studio', machine: 'Studio', silent_since: null, restart_here: false });
  const mini = await held(ARCH);
  assert.deepEqual([mini?.machine, mini?.restart_here, typeof mini?.silent_since], ['old-mini', true, 'number']);

  const press = (agent: string, id: string) => client.call('agent.restart_here', { agent, request_id: id });
  await assert.rejects(press(DOCS, 'rh-1'), (e: RpcError) => e.data?.gate === 'state' && /Studio is online/.test(e.message));
  assert.equal((await press(ARCH, 'rh-3')).said, 'it waits for old-mini');
  assert.equal((await client.call('agent.get', { agent: ARCH })).held_on, null);
  const listed = (await client.call('agents.list', {})).agents.find((a) => a.key === ARCH);
  assert.equal(listed?.node, 'n-d-mini');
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

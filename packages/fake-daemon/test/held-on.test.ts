import { test } from 'node:test';
import assert from 'node:assert/strict';
import { holdPlaced } from '#src/heldon.ts';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

const TERM = 'handline.term-build';
const ARCH = 'handline.architect';

test('held_on names the lent machine an agent is on, and since when it is silent', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.admin.placed.set(ARCH, 'n-d-mini'); // on old-mini, offline
  holdPlaced(daemon);
  await client.start();
  const held = async (agent: string) => (await client.call('agent.get', { agent })).held_on;
  assert.equal(await held('handline.auditor'), null);
  assert.deepEqual(await held(TERM), { node: 'n-d-studio', machine: 'Studio', silent_since: null });
  const mini = await held(ARCH);
  assert.deepEqual([mini?.machine, typeof mini?.silent_since], ['old-mini', 'number']);
  client.close();
});

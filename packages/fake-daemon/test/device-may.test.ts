import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test("devices.list gives the owner every control on their own machine, Update but no Remove on the main, and only Remove on another person's", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'sharing');
  await client.start();
  const r = (await client.call('devices.list', {})) as { devices: { id: string; may?: string[] }[] };
  const may = (id: string) => r.devices.find((d) => d.id === id)?.may;
  assert.deepEqual(may('d-master'), ['update', 'switch', 'rename']);
  assert.deepEqual(may('d-share-mini'), ['update', 'switch', 'rename', 'make_main', 'remove']);
  assert.deepEqual(may('d-share-mina'), ['remove']);
  assert.deepEqual(may('d2'), ['rename', 'remove']);
  client.close();
});

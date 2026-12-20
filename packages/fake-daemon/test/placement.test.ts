import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

test("a person's second account asks how their agents are placed, until they answer, and only they answer it", async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'placement');
  await client.start();
  const mina = daemon.people.list().people.find((p) => p.display_name === 'Mina Lee')!.key;
  const asks = async () => Object.fromEntries((await client.call('accounts.list', {})).accounts.map((a) => [a.name, a.placement_ask]));
  assert.deepEqual(await asks(), { alpha: false, beta: false, gamma: false, 'mina-work': true, 'mina-home': true });
  await assert.rejects(
    client.call('setting.set', { key: 'account_split', person: mina, value: 'auto', request_id: 'p1' }),
    (e: RpcError) => e.code === 'refused' && e.data?.gate === 'person',
  );
  assert.equal(daemon.accounts.placement.set(mina, 'manual', mina), 'agents stay on their accounts');
  assert.deepEqual((await asks())['mina-home'], false);
  const row = (await client.call('settings.list', { person: mina })).settings[0];
  assert.deepEqual([row.key, row.value, row.differs], ['account_split', 'manual', true]);
  client.close();
});

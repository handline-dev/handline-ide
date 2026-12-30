import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('the sharing seed: each Mac shares by its person, and only that person sets it', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'sharing');
  await client.start();
  const share = async (device: string) => (await client.call('settings.list', { device })).settings.find((i) => i.key === 'share')!;
  const mina = daemon.admin.personOfNode('n-d-share-mina');
  const row = async (d: string) => {
    const r = await share(d);
    return [r.value, r.default, r.changed_by];
  };
  assert.deepEqual(await row('n-d-share-mini'), ['team', 'off', 'p1']);
  assert.deepEqual(await row('n-d-share-air'), ['off', 'off', null]);
  assert.deepEqual(await row('n-d-share-mina'), ['team', 'off', mina]);
  await assert.rejects(
    client.call('setting.set', { key: 'share', device: 'n-d-share-mina', value: 'team', request_id: 'sh-2' }),
    (e: RpcError) => e.data?.gate === 'person',
  );
  await client.call('setting.set', { key: 'share', device: 'n-d-share-air', reset: true, request_id: 'sh-3' });
  assert.deepEqual(await row('n-d-share-air'), ['off', 'off', null]);
  await client.call('setting.set', { key: 'share', device: 'n-d-share-air', value: 'people', request_id: 'sh-4' });
  await client.call('setting.set', { key: 'share_with', device: 'n-d-share-air', value: [mina], request_id: 'sh-5' });
  const withs = (await client.call('settings.list', { device: 'n-d-share-air' })).settings.find((i) => i.key === 'share_with')!;
  assert.deepEqual([withs.value, withs.differs], [[mina], true]);
  client.close();
});

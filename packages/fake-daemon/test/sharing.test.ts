import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('the sharing seed: the cluster shares when busy, each Mac lends by its person, and only that person sets it', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'sharing');
  await client.start();
  const lend = async (device: string) => (await client.call('settings.list', { device })).settings.find((i) => i.key === 'lend')!;
  const sharing = async () => (await client.call('settings.list', {})).settings.find((i) => i.key === 'sharing')!;
  assert.deepEqual([(await sharing()).value, (await sharing()).choices], ['busy', ['always', 'busy', 'never']]);
  await client.call('setting.set', { key: 'sharing', value: 'never', request_id: 'sh-1' });
  assert.equal((await sharing()).value, 'never');
  const mina = daemon.admin.personOfNode('n-d-share-mina');
  const row = async (d: string) => {
    const r = await lend(d);
    return [r.value, r.default, r.changed_by];
  };
  assert.deepEqual(await row('n-d-share-mini'), ['idle', 'idle', null]);
  assert.deepEqual(await row('n-d-share-air'), ['never', 'idle', 'human']);
  assert.deepEqual(await row('n-d-share-mina'), ['idle', 'never', mina]);
  await assert.rejects(
    client.call('setting.set', { key: 'lend', device: 'n-d-share-mina', value: 'always', request_id: 'sh-2' }),
    (e: RpcError) => e.data?.gate === 'person',
  );
  await client.call('setting.set', { key: 'lend', device: 'n-d-share-air', reset: true, request_id: 'sh-3' });
  assert.deepEqual(await row('n-d-share-air'), ['idle', 'idle', null]);
  const nodes = (await client.call('node.status', {})).nodes;
  assert.deepEqual(
    nodes.map((n) => [n.name, n.lent_week ?? null]),
    [
      [nodes[0].name, null],
      ['Mac mini', { runs: 14, minutes: 63.5 }],
      ['MacBook Air', null],
      ["Mina's MacBook", null],
    ],
  );
  const page = await client.call('chat.page', { agent: 'handline.architect' }); // local-ref-ok: a fixture agent name
  assert.equal(page.items.find((i) => i.kind === 'tool' && i.ran_on)?.ran_on, 'Mac mini');
  client.close();
});

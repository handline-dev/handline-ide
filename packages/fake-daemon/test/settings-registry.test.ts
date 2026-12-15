import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

test('settings.list answers each scope as the live daemon does: its rows, the cluster value as an agent default, its own value', async () => {
  const { client } = setup();
  await client.start();
  const cluster = await client.call('settings.list', {});
  assert.deepEqual([cluster.scope, cluster.target], ['cluster', '']);
  assert.ok(cluster.settings.some((i) => i.key === 'cost_ask_times') && !cluster.settings.some((i) => i.key === 'update_channel'));
  const agent = await client.call('settings.list', { agent: 'a1' });
  assert.deepEqual([agent.scope, agent.target], ['agent', 'a1']);
  assert.ok(agent.settings.every((i) => i.scopes.includes('agent')));
  const ws = await client.call('settings.list', { workspace: 'app' });
  assert.deepEqual(
    ws.settings.map((i) => i.key),
    ['review_required', 'summary_required', 'land_by'],
  );
  const device = await client.call('settings.list', { device: '' });
  assert.deepEqual([device.scope, device.target], ['device', 'local']);
  assert.deepEqual(
    device.settings.map((i) => [i.key, i.value, i.default]),
    [['update_channel', null, null]],
  );
  client.close();
});

test('setting.set keeps a value at its scope and Reset takes it back; a wrong scope, kind or a device with no Mac app is refused', async () => {
  const { client } = setup();
  await client.start();
  const effort = async (p: object) => (await client.call('settings.list', p)).settings.find((i) => i.key === 'effort')!;
  const done = await client.call('setting.set', { key: 'effort', agent: 'a1', value: 'max', request_id: 's1' });
  assert.equal(done.accepted, true);
  assert.deepEqual([(await effort({ agent: 'a1' })).value, (await effort({ agent: 'a1' })).differs], ['max', true]);
  assert.equal((await effort({})).value, 'high');
  await client.call('setting.set', { key: 'effort', agent: 'a1', reset: true, request_id: 's2' });
  assert.deepEqual([(await effort({ agent: 'a1' })).value, (await effort({ agent: 'a1' })).differs], ['high', false]);
  assert.equal((await client.call('settings.list', { agent: null } as never)).scope, 'cluster');
  await client.call('setting.set', { key: 'effort', value: 'low', request_id: 's3' });
  assert.deepEqual([(await effort({})).value, (await effort({ agent: 'a6' })).default], ['low', 'low']);
  // the cluster row names the agents whose own value differs from it, as the stored values say
  assert.deepEqual((await effort({})).differ, ['a2', 'a3', 'a4', 'a5']);
  await client.call('setting.set', { key: 'effort', agent: 'a2', value: 'low', request_id: 's4' });
  assert.deepEqual([(await effort({})).differ, (await effort({ agent: 'a2' })).differs], [['a3', 'a4', 'a5'], false]);
  const fails = async (p: object, code: string, gate?: string) =>
    assert.rejects(client.call('setting.set', { request_id: 'x', ...p } as never), (e: RpcError) => {
      assert.equal(e.code, code);
      if (gate) assert.equal(e.gate, gate);
      return true;
    });
  await fails({ key: 'land_by', agent: 'a1', value: 'x' }, 'bad_request');
  await fails({ key: 'cost_ask_times', value: -1 }, 'bad_request');
  await fails({ key: 'nope', value: 1 }, 'bad_request');
  await fails({ key: 'update_channel', device: '', value: 'nightly' }, 'refused', 'app');
  client.close();
});

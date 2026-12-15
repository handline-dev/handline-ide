import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';
import type { SettingKey } from '@handline/contract';
import { newSession } from '#src/session.ts';

test('settings.list answers each scope as the live daemon does: its rows, the cluster value as an agent default, its own value', async () => {
  const { client } = setup();
  await client.start();
  const cluster = await client.call('settings.list', {});
  assert.deepEqual([cluster.scope, cluster.target], ['cluster', '']);
  assert.ok(cluster.settings.some((i) => i.key === 'compact_at_task_end') && !cluster.settings.some((i) => i.key === 'update_channel'));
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
  await fails({ key: 'agent_cap', value: -1 }, 'bad_request');
  await fails({ key: 'nope', value: 1 }, 'bad_request');
  await fails({ key: 'update_channel', device: '', value: 'nightly' }, 'refused', 'app');
  client.close();
});

test("a helper's variables, secrets and settings are its agent's; its effort stays its own", async () => {
  const { client, daemon } = setup();
  await client.start();
  const agent = 'handline.auditor'; // local-ref-ok, a fake agent's key
  const { fx } = daemon.sessions.get(agent)!;
  daemon.sessions.set('a9', newSession({ ...fx, name: 'a9', view: { hired_from: agent } }, new Date().toISOString()));
  const value = async (at: string, key: string) =>
    (await client.call('settings.list', { agent: at })).settings.find((i) => i.key === key)!.value;
  const both = async (key: string) => [await value(agent, key), await value('a9', key)];
  const set = (at: string, key: SettingKey, v: unknown) =>
    client.call('setting.set', { agent: at, key, value: v, request_id: `${at}${key}${v}` });

  await set(agent, 'env.PORT', '9999');
  assert.deepEqual(await both('env.PORT'), ['9999', '9999']);
  await set('a9', 'env.PORT', '8888');
  assert.deepEqual(await both('env.PORT'), ['8888', '8888']);
  await client.call('setting.set', { agent: 'a9', key: 'env.PORT', reset: true, request_id: 'r1' });
  assert.deepEqual(await both('env.PORT'), ['5173', '5173']);

  const secrets = async (at: string) => (await client.call('secrets.list', { agent: at })).secrets.map((s) => [s.name, s.target]);
  await client.call('secret.set', { agent: 'a9', name: 'TOK', value: 'x', request_id: 't1' });
  assert.deepEqual([await secrets(agent), await secrets('a9')], [[['TOK', agent]], [['TOK', agent]]]);
  await client.call('secret.remove', { agent: 'a9', name: 'TOK', request_id: 't2' });
  assert.deepEqual([await secrets(agent), await secrets('a9')], [[], []]);

  await set('a9', 'context_k', 250);
  assert.deepEqual(await both('context_k'), [250, 250]);
  const context = async (at: string) => (await client.call('agent.get', { agent: at })).settings?.context_k;
  assert.deepEqual([await context(agent), await context('a9')], ['250', '250']);
  daemon.sessions.get('a9')!.open = true;
  assert.equal((await client.call('agent.strip', { agent: 'a9' })).ctx_limit, 250_000);
  const on = true;
  await set('a9', 'compact_at_task_end', on);
  assert.deepEqual(await both('compact_at_task_end'), [on, on]);
  assert.equal((await client.call('settings.get', { agent })).overrides?.compact_at_task_end, true);
  assert.equal((await client.call('settings.get', { agent: 'a9' })).overrides?.compact_at_task_end, true);

  const before = await value(agent, 'effort');
  await set('a9', 'effort', 'max');
  assert.deepEqual(await both('effort'), [before, 'max']);
  client.close();
});

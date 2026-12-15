import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

const KEYS = [
  'dev_mode',
  'cost_ask_times',
  'projects_folder',
  'push_allow',
  'push_decide',
  'push_review',
  'push_done',
  'push_by_hand',
  'push_sound',
  'account_split',
  'block_screen_capture',
  'compact_at_task_end',
  'screencapture_via_handline',
  'usage_policy',
  'cluster_name',
  'network_addresses',
  'keep_awake',
  'reap_orphans',
  'default_model_claude',
  'default_effort_claude',
  'default_model_codex',
  'default_effort_codex',
];

test('settings.get serves every SettingsValues key, a setting reads back, and null restores the default', async () => {
  const { client, daemon } = setup();
  await client.start();
  const first = await client.call('settings.get', {});
  assert.deepEqual(Object.keys(first.values).sort(), [...KEYS].sort());
  await client.call('setting.set', { key: 'usage_policy', value: 'fast', request_id: 'l1-a' });
  await client.call('setting.set', { key: 'push_done', value: false, request_id: 'l1-a2' });
  const set = await client.call('settings.get', {});
  assert.deepEqual([set.values.usage_policy, set.values.push_done], ['fast', false]);
  await client.call('setting.set', { key: 'usage_policy', reset: true, request_id: 'l1-b' });
  assert.equal((await client.call('settings.get', {})).values.usage_policy, 'pace');
  assert.deepEqual([first.values.keep_awake], ['off']);
  await assert.rejects(
    client.call('setting.set', { key: 'keep_awake', value: 'always', request_id: 'l1-d' }),
    (e: RpcError) => e.code === 'bad_request',
  );
  // an agent's own value stands beside the cluster's
  const agent = [...daemon.sessions.keys()][0];
  await client.call('setting.set', { key: 'cost_ask_times', value: 10, request_id: 'l1-j' });
  await client.call('setting.set', { key: 'cost_ask_times', agent, value: 0, request_id: 'l1-k' });
  assert.equal((await client.call('settings.get', {})).values.cost_ask_times, 10);
  const own = (await client.call('settings.get', { agent })) as { overrides?: Record<string, unknown> };
  assert.equal(own.overrides?.cost_ask_times, 0);
  await client.call('setting.set', { key: 'keep_awake', value: 'working', request_id: 'l1-e' });
  const awake = (await client.call('settings.get', {})).values;
  assert.deepEqual([awake.keep_awake], ['working']);
  client.close();
});

test('daemon.status keep_awake follows the setting: held under on, since the start; not under off', async () => {
  const { client } = setup();
  await client.start();
  assert.deepEqual((await client.call('daemon.status', {})).keep_awake, { mode: 'off', held: false });
  await client.call('setting.set', { key: 'keep_awake', value: 'on', request_id: 'k1' });
  const st = await client.call('daemon.status', {});
  assert.deepEqual(st.keep_awake, { mode: 'on', held: true, since: st.started_at });
});

test('daemon.status keep_awake under working is held only while a session runs', async () => {
  const { client, daemon } = setup();
  await client.start();
  for (const s of daemon.sessions.values()) s.state = 'idle';
  await client.call('setting.set', { key: 'keep_awake', value: 'working', request_id: 'k2' });
  assert.deepEqual((await client.call('daemon.status', {})).keep_awake, { mode: 'working', held: false });
  daemon.sessions.values().next().value!.state = 'running';
  assert.equal((await client.call('daemon.status', {})).keep_awake?.held, true);
});

test('lease.get gives each shared run as a pool: its at_once, who holds a turn and who waits', async () => {
  const { client } = setup();
  await client.start();
  const kinds = Object.fromEntries((await client.call('lease.get', {})).kinds.map((k) => [k.kind, k]));
  const build = kinds['mac:ios-build'];
  assert.deepEqual([build?.max, build?.held.length, build?.queue.map((w) => w.agent)], [1, 1, ['handline.term-build']]);
  assert.equal(kinds['w1:check']?.max, 2);
  client.close();
});

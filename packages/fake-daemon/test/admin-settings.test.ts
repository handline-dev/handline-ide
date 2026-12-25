import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup, until } from '#src/helpers.ts';

const KEYS = [
  'dev_mode',
  'projects_folder',
  'push_allow',
  'push_decide',
  'push_review',
  'push_done',
  'push_by_hand',
  'push_sound',
  'read_deadline',
  'compact_at_task_end',
  'usage_policy',
  'pace_ahead_pts',
  'cluster_name',
  'network_addresses',
  'keep_awake',
  'sharing',
  'default_model_claude',
  'default_effort_claude',
  'default_model_codex',
  'default_effort_codex',
  'recent_asks',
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
  await client.call('setting.set', { key: 'compact_at_task_end', value: true, request_id: 'l1-j' });
  await client.call('setting.set', { key: 'compact_at_task_end', agent, value: false, request_id: 'l1-k' });
  assert.equal((await client.call('settings.get', {})).values.compact_at_task_end, true);
  const own = (await client.call('settings.get', { agent })) as { overrides?: Record<string, unknown> };
  assert.equal(own.overrides?.compact_at_task_end, false);
  await client.call('setting.set', { key: 'keep_awake', value: 'working', request_id: 'l1-e' });
  const awake = (await client.call('settings.get', {})).values;
  assert.deepEqual([awake.keep_awake], ['working']);
  client.close();
});

test('setting.set refuses a config value the registry does not take, and keeps the old one', async () => {
  const { client } = setup();
  await client.start();
  const refuses = (p: { key: string; value: unknown }, field: string) =>
    assert.rejects(
      client.call('setting.set', { request_id: `bad-${JSON.stringify(p)}`, ...p } as never),
      (e: RpcError) => e.code === 'bad_request' && e.data?.field === field,
    );
  await client.call('setting.set', { key: 'usage_policy', value: 'fast', request_id: 'cv-1' });
  await refuses({ key: 'usage_policy', value: 'sideways' }, 'usage_policy');
  await refuses({ key: 'usage_policy', value: 7 }, 'value');
  await refuses({ key: 'usage_policy', value: null }, 'value');
  const { values } = await client.call('settings.get', {});
  assert.deepEqual([values.usage_policy], ['fast']);
  await client.call('setting.set', { key: 'usage_policy', value: 'pace', request_id: 'cv-2' });
  assert.equal((await client.call('settings.get', {})).values.usage_policy, 'pace');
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

test('daemon.status and status.changed carry relay page availability as it changes', async (t) => {
  const { client, daemon } = setup();
  const entitled = setup({ daemon: { relayPages: true } });
  t.after(() => {
    client.close();
    entitled.client.close();
  });
  await Promise.all([client.start(), entitled.client.start()]);
  const status = () => client.call('daemon.status', {});
  assert.equal((await status()).relay_pages, false);
  assert.equal((await entitled.client.call('daemon.status', {})).relay_pages, true);

  const changes: unknown[] = [];
  client.onEvent((event) => {
    if (event.topic === 'status' && event.type === 'status.changed') changes.push(event.data?.relay_pages);
  });
  await client.subscribe(['status']);
  daemon.setRelayPages(true);
  await until(() => changes.length >= 1, 'relay pages granted');
  assert.equal((await status()).relay_pages, true);

  daemon.setRelayPages(false);
  await until(() => changes.length >= 2, 'relay pages revoked');
  assert.equal((await status()).relay_pages, false);
  assert.deepEqual(changes, [true, false]);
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

test("an agent's setting.set is refused at every scope, a comment or not, with the settings proposal to ask by", async () => {
  const { client } = setup({ role: 'agent' });
  await client.start();
  const refused = (p: Record<string, unknown>, says: RegExp) =>
    assert.rejects(
      client.call('setting.set', { request_id: `r-${Math.random()}`, ...p } as never),
      (e: RpcError) => e.gate === 'founder' && says.test(e.message),
    );
  await refused({ key: 'keep_awake', value: 'on' }, /hl propose settings keep_awake=<value> --why/);
  await refused({ key: 'review_required', value: true, workspace: 'app' }, /--workspace app/);
  await refused({ key: 'model', value: 'opus', agent: 'a1', comment: 7 }, /--agent a1/);
  await refused({ key: 'model', reset: true, agent: 'a1' }, /hl propose settings --reset model --agent a1 --why/);
  await refused({ key: 'sandbox_allow', value: '', agent: 'a1' }, /hl propose sandbox/);
  client.close();
});

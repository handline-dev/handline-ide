import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

const KEYS = [
  'park_timeout_s',
  'handoff_note',
  'ignore_cache_expiry',
  'dev_mode',
  'bg_grace_s',
  'move_background_wait_s',
  'cost_ask_times',
  'notice_digest_s',
  'token_prices',
  'input_hold_idle_s',
  'screen_give_back_s',
  'projects_folder',
  'handoff_prompt',
  'push_allow',
  'push_decide',
  'push_review',
  'push_done',
  'push_by_hand',
  'push_sound',
  'account_split',
  'block_screen_capture',
  'compact_at_task_end',
  'compact_now_stops_turn',
  'no_silence_reminder',
  'lean_prompt',
  'screencapture_via_handline',
  'screen_fix_lines',
  'screen_fix_known_folders',
  'landed_deadline_s',
  'usage_policy',
  'worktree_remove_on_sleep',
  'node_battery_switch',
  'move_offer',
  'node_build_auto',
  'cluster_name',
  'port_range',
  'network_addresses',
  'keep_awake',
  'reap_orphans',
  'default_model_claude',
  'default_effort_claude',
  'default_model_codex',
  'default_effort_codex',
  'undo_s',
];

test('settings.get serves every SettingsValues key, a setting reads back, and null restores the default', async () => {
  const { client, daemon } = setup();
  await client.start();
  const first = await client.call('settings.get', {});
  assert.deepEqual(Object.keys(first.values).sort(), [...KEYS].sort());
  assert.equal(first.timings.bg_grace_s, 300);
  await client.call('setting.set', { key: 'usage_policy', value: 'fast', request_id: 'l1-a' });
  await client.call('setting.set', { key: 'push_done', value: false, request_id: 'l1-a2' });
  const set = await client.call('settings.get', {});
  assert.deepEqual([set.values.usage_policy, set.values.push_done], ['fast', false]);
  await client.call('setting.set', { key: 'usage_policy', reset: true, request_id: 'l1-b' });
  assert.equal((await client.call('settings.get', {})).values.usage_policy, 'pace');
  // how long a gate waits for a pull request to land: a week, until it is set
  assert.equal(first.values.landed_deadline_s, 604800);
  await client.call('setting.set', { key: 'landed_deadline_s', value: 172800, request_id: 'l1-f' });
  assert.equal((await client.call('settings.get', {})).values.landed_deadline_s, 172800);
  await client.call('setting.set', { key: 'landed_deadline_s', reset: true, request_id: 'l1-g' });
  assert.equal((await client.call('settings.get', {})).values.landed_deadline_s, 604800);
  assert.deepEqual([first.values.keep_awake], ['off']);
  await assert.rejects(
    client.call('setting.set', { key: 'keep_awake', value: 'always', request_id: 'l1-d' }),
    (e: RpcError) => e.code === 'bad_request',
  );
  // undo seconds: 5 until set, 0 to 30
  assert.equal(first.values.undo_s, 5);
  await assert.rejects(
    client.call('setting.set', { key: 'undo_s', value: 31, request_id: 'l1-h' }),
    (e: RpcError) => e.code === 'bad_request',
  );
  await client.call('setting.set', { key: 'undo_s', value: 0, request_id: 'l1-i' });
  assert.equal((await client.call('settings.get', {})).values.undo_s, 0);
  // a person's hold of a screen goes back after 30 s, set at the cluster or at one agent
  const agent = [...daemon.sessions.keys()][0];
  assert.equal(first.values.screen_give_back_s, 30);
  await client.call('setting.set', { key: 'screen_give_back_s', value: 10, request_id: 'l1-j' });
  await client.call('setting.set', { key: 'screen_give_back_s', agent, value: 0, request_id: 'l1-k' });
  assert.equal((await client.call('settings.get', {})).values.screen_give_back_s, 10);
  const own = (await client.call('settings.get', { agent })) as { overrides?: Record<string, unknown> };
  assert.equal(own.overrides?.screen_give_back_s, 0);
  await client.call('setting.set', { key: 'keep_awake', value: 'working', request_id: 'l1-e' });
  const awake = (await client.call('settings.get', {})).values;
  assert.deepEqual([awake.keep_awake], ['working']);
  client.close();
});

test('setting.set refuses a config value the registry does not take, at the cluster and at an agent, and keeps the old one', async () => {
  const { client, daemon } = setup();
  await client.start();
  const agent = [...daemon.sessions.keys()][0];
  const refuses = (p: { key: string; value: unknown; agent?: string }, field: string) =>
    assert.rejects(
      client.call('setting.set', { request_id: `bad-${JSON.stringify(p)}`, ...p } as never),
      (e: RpcError) => e.code === 'bad_request' && e.data?.field === field,
    );
  await client.call('setting.set', { key: 'usage_policy', value: 'fast', request_id: 'cv-1' });
  await refuses({ key: 'usage_policy', value: 'sideways' }, 'usage_policy');
  await refuses({ key: 'usage_policy', value: 7 }, 'value');
  await refuses({ key: 'usage_policy', value: null }, 'value');
  await refuses({ key: 'bg_grace_s', value: 0 }, 'bg_grace_s');
  await refuses({ key: 'account_split', value: 'sideways', agent }, 'account_split');
  const { values } = await client.call('settings.get', {});
  assert.deepEqual([values.usage_policy, values.bg_grace_s], ['fast', 300]);
  const own = (await client.call('settings.get', { agent })) as { overrides?: Record<string, unknown> };
  assert.equal(own.overrides?.account_split, undefined);
  await client.call('setting.set', { key: 'usage_policy', value: 'pace', request_id: 'cv-2' });
  assert.equal((await client.call('settings.get', {})).values.usage_policy, 'pace');
  client.close();
});

test('move_offer is a setting, off at first; node.status marks a machine the offer names only while it is on, and every row says', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.admin.lend({ id: 'd-mm', name: 'Mac mini', kind: 'mac', on: true, lent: { move_offer: true } });
  const offers = async () => (await client.call('node.status', {})).nodes.map((n) => [n.name, (n as Record<string, unknown>).move_offer]);
  assert.equal((await client.call('settings.get', {})).values.move_offer, false);
  assert.deepEqual(await offers(), [
    ['mac', false],
    ['Mac mini', false],
  ]);
  await client.call('setting.set', { key: 'move_offer', value: true, request_id: 'mo-1' });
  assert.equal((await client.call('settings.get', {})).values.move_offer, true);
  assert.deepEqual(await offers(), [
    ['mac', false],
    ['Mac mini', true],
  ]);
  client.close();
});

test('settings.get shows the built-in handoff prompt and who sets their own; a short prompt is refused and line breaks are joined', async () => {
  const { client } = setup();
  await client.start();
  const got = await client.call('settings.get', {});
  assert.equal(got.handoff_prompt_default, got.values.handoff_prompt);
  assert.deepEqual(got.handoff_prompt_own, []);
  await assert.rejects(
    client.call('setting.set', { key: 'handoff_prompt', value: ' too short ', request_id: 'h1-a' }),
    (e: RpcError) => e.code === 'bad_request',
  );
  await client.call('setting.set', { key: 'handoff_prompt', value: 'Write {path}:\n what is next,\r\n and why.', request_id: 'h1-b' });
  assert.equal((await client.call('settings.get', {})).values.handoff_prompt, 'Write {path}: what is next, and why.');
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

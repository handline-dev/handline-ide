import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';
import type { SettingKey } from '@handline/contract';
import { newSession } from '#src/session.ts';
import { TOOL_MODELS } from '#src/toolmodels.ts';
import { FakeNodeLimits } from '#src/nodelimits.ts';

test('solo moves between devices of the same person', () => {
  const people: Record<string, string> = { one: 'a', two: 'a', three: 'b' };
  const limits = new FakeNodeLimits(
    (node) => node,
    (device) => people[device],
  );
  limits.set('one', 'own_tasks', 'solo');
  limits.set('three', 'own_tasks', 'solo');
  limits.set('two', 'own_tasks', 'solo');
  assert.equal(limits.ownOf('one'), 'together');
  assert.equal(limits.ownOf('two'), 'solo');
  assert.equal(limits.ownOf('three'), 'solo');
  for (const pick of ['standby', 'together', null]) {
    limits.set('two', 'own_tasks', 'solo');
    limits.set('one', 'own_tasks', pick);
    assert.equal(limits.ownOf('two'), 'together', `${pick} left the other on solo`);
    assert.equal(limits.ownOf('three'), 'solo');
  }
});

test('own tasks preview ends the solo on another device of the person', async () => {
  const { client, daemon } = setup();
  for (const session of daemon.sessions.values()) session.open = false;
  const agent = daemon.sessions.get('handline.architect')!; // local-ref-ok
  agent.open = true;
  agent.node = 'm-fake';
  daemon.admin.lend({ id: 'other', name: 'Other', kind: 'mac' });
  daemon.admin.limits.set('other', 'own_tasks', 'solo');
  await client.start();
  assert.deepEqual((await client.call('node.own_tasks_preview', { node: 'm-fake', value: 'together' })).moves, []);
  client.close();
});

test('own tasks preview is a read and refuses old choices', async () => {
  const { client } = setup();
  await client.start();
  const before = await client.call('settings.list', { device: '' });
  const preview = await client.call('node.own_tasks_preview', { node: 'm-fake', value: 'standby' });
  assert.ok(Array.isArray(preview.moves));
  assert.deepEqual(await client.call('settings.list', { device: '' }), before);
  await assert.rejects(client.call('node.own_tasks_preview', { node: 'm-fake', value: 'picked' as 'standby' }));
  client.close();
});

test('own tasks preview keeps a busy eligible session and moves one off standby', async () => {
  for (const shared of [false, true]) {
    const { client, daemon } = setup();
    for (const session of daemon.sessions.values()) session.open = false;
    const agent = daemon.sessions.get('handline.architect')!; // local-ref-ok
    agent.open = true;
    agent.node = 'm-fake';
    if (shared) {
      daemon.admin.lend({ id: 'off', name: 'Offline', kind: 'mac', connected: false });
      daemon.admin.lend({ id: 'other', name: 'Other', kind: 'mac' });
      daemon.admin.shares.set({ key: 'share', node: 'n-other' }, 'team', 'p1');
      daemon.accounts.add({ name: 'shared-login', machines: ['n-other'] });
    }
    await client.start();
    const preview = async (value: 'solo' | 'together' | 'standby') =>
      (await client.call('node.own_tasks_preview', { node: 'm-fake', value })).moves;
    assert.deepEqual(await preview('solo'), []);
    daemon.admin.limits.set('d-master', 'cpu_limit_pct', 25);
    assert.deepEqual(await preview('solo'), []);
    if (!shared) assert.deepEqual(await preview('together'), []);
    assert.deepEqual(await preview('standby'), [{ agent: 'handline.architect', to: shared ? 'n-other' : null }]); // local-ref-ok
    client.close();
  }
});

test('settings.list answers each scope as the live daemon does: its rows, the cluster value as an agent default, its own value', async () => {
  const { client } = setup();
  await client.start();
  const cluster = await client.call('settings.list', {});
  assert.deepEqual([cluster.scope, cluster.target], ['cluster', '']);
  assert.ok(cluster.settings.some((i) => i.key === 'compact_at_task_end') && cluster.settings.some((i) => i.key === 'update_channel'));
  const agent = await client.call('settings.list', { agent: 'a1' });
  assert.deepEqual([agent.scope, agent.target], ['agent', 'a1']);
  assert.ok(agent.settings.every((i) => i.scopes.includes('agent')));
  const ws = await client.call('settings.list', { workspace: 'app' });
  assert.deepEqual(
    ws.settings.map((i) => i.key),
    ['review_required', 'summary_required', 'land_by', 'env.NODE_ENV', 'env.PORT'],
  );
  // an environment variable's cluster row names the agents with their own value, as any setting an agent keeps
  assert.deepEqual(cluster.settings.find((i) => i.key === 'env.PORT')?.differ, ['handline.term-build']); // local-ref-ok
  const device = await client.call('settings.list', { device: '' });
  assert.deepEqual([device.scope, device.target], ['device', 'local']);
  assert.deepEqual(
    device.settings.map((i) => [i.key, i.value, i.default]),
    [
      ['cpu_limit_pct', 90, 90],
      ['cellular_limit', true, true],
      ['own_tasks', 'together', 'together'],
      ['share', 'off', 'off'],
    ],
  );
  client.close();
});

test('setting.set keeps a value at its scope and Reset takes it back; a wrong scope or kind is refused', async () => {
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
  await fails({ key: 'update_channel', value: 'beta' }, 'bad_request');
  await fails({ key: 'update_channel', reset: true }, 'bad_request');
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
  await client.call('secret.set', { agent, name: 'TOK', value: 'y', runs_only: true, request_id: 't3' });
  const runsOnly = async () => (await client.call('secrets.list', { agent })).secrets.map((s) => s.runs_only);
  assert.deepEqual(await runsOnly(), [true], 'one secret per name: kept for runs only, the session one goes');
  await client.call('secret.remove', { agent: 'a9', name: 'TOK', request_id: 't2' });
  assert.deepEqual(await runsOnly(), [true]);
  await client.call('secret.remove', { agent, name: 'TOK', runs_only: true, request_id: 't4' });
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

const AGENT = 'handline.auditor'; // local-ref-ok, a fake agent's key

/** key at AGENT: settings.list's value, default and differs, and agent.get's settings value. */
async function shown(client: ReturnType<typeof setup>['client'], key: 'mode' | 'effort') {
  const i = (await client.call('settings.list', { agent: AGENT })).settings.find((x) => x.key === key)!;
  return [i.value, i.default, i.differs, (await client.call('agent.get', { agent: AGENT })).settings?.[key]];
}

test("an agent's mode is shown held down to its workspace's mode_max, and a reset leaves it none of its own", async () => {
  const { client, daemon } = setup();
  await client.start();
  const { workspace } = await client.call('agent.get', { agent: AGENT });
  let n = 0;
  const cap = (value: string | null) => daemon.rules.put({ workspace, key: 'mode_max', value });
  const mode = (p: object) => client.call('setting.set', { key: 'mode', agent: AGENT, request_id: `mode${n++}`, ...p } as never);

  assert.deepEqual(await shown(client, 'mode'), ['auto', 'auto', false, 'auto']);
  await mode({ value: 'acceptEdits' });
  await cap('default');
  assert.deepEqual(await shown(client, 'mode'), ['default', 'default', true, 'default']);
  await mode({ value: 'plan' });
  assert.deepEqual(await shown(client, 'mode'), ['plan', 'default', true, 'plan']);
  await mode({ reset: true });
  assert.deepEqual(await shown(client, 'mode'), ['default', 'default', false, 'default']);
  const { fx } = daemon.sessions.get(AGENT)!;
  fx.view = { ...fx.view, workspace: '' }; // of no workspace: under no cap
  assert.deepEqual(await shown(client, 'mode'), ['auto', 'auto', false, 'auto']);
  fx.view = { ...fx.view, workspace };
  await cap(null);
  assert.deepEqual(await shown(client, 'mode'), ['auto', 'auto', false, 'auto']);
  client.close();
});

test("an agent's kept effort its model does not take is shown as the one a session starts with, on its row too", async (t) => {
  const { client } = setup();
  await client.start();
  const set = (key: SettingKey, value: string) => client.call('setting.set', { key, agent: AGENT, value, request_id: `${key}${value}` });
  await set('model', 'claude-opus-5');
  await set('effort', 'max');
  const opus = TOOL_MODELS.find((m) => m.id === 'claude-opus-5')!;
  const all = opus.efforts;
  t.after(() => (opus.efforts = all));
  opus.efforts = ['low', 'medium'];
  assert.deepEqual(await shown(client, 'effort'), ['medium', 'medium', true, 'medium']);
  assert.equal((await client.call('agent.get', { agent: AGENT })).effort, 'medium');
  client.close();
});

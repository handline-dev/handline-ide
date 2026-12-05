import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError } from '@handline/client';
import { setup, until } from '#src/helpers.ts';
import { PLAIN_NAMES } from '#src/workspaces.ts';

const make = (name: string, more: Record<string, unknown> = {}) => ({
  name,
  workspace: 'handline',
  role: 'worker',
  base: 'main',
  request_id: `req-${name}`,
  ...more,
});

test('agent.create replies with an operation that runs to done, and the agent appears running', async () => {
  const { client, daemon } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'operations' && seen.push(e));
  await client.subscribe(['operations', 'agents']);
  const r = await client.call('agent.create', make('made'));
  assert.equal(r.accepted, true);
  await until(() => seen.some((e) => (e.data as { state: string }).state === 'done'), 'done');
  const steps = seen.map((e) => (e.data as { step: string | null }).step);
  assert.deepEqual(steps, ['registering the agent', 'making its worktree', 'starting the agent', null]);
  const op = await client.call('operation.get', { operation: r.operation });
  // Its key is the dotted name; the result names it as anyone reads it, workspace/name.
  const key = ['handline', 'made'].join('.');
  assert.deepEqual([op.state, op.agent, op.result], ['done', key, { agent: 'handline/made', registered: true }]);
  assert.equal(daemon.sessions.get('handline.made')?.state, 'idle');
  assert.equal(
    daemon.admin.worktrees.rows.some((w) => w.owner === 'handline.made' && w.repo === 'handline'),
    true,
  );
  client.close();
});

test('a base the repo does not have fails the operation and leaves the agent registered', async () => {
  const { client, daemon } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'operations' && seen.push(e));
  await client.subscribe(['operations']);
  const r = await client.call('agent.create', make('bad', { base: 'nope' }));
  await until(() => seen.some((e) => (e.data as { state: string }).state === 'failed'), 'failed');
  const op = await client.call('operation.get', { operation: r.operation });
  assert.deepEqual(
    [op.state, op.message, op.result],
    ['failed', 'no branch nope in handline', { agent: 'handline/bad', registered: true }],
  );
  assert.equal(daemon.sessions.get('handline.bad')?.state, 'parked');
  client.close();
});

test('agent.create checks its params in order and starts nothing when one is wrong', async () => {
  const { client, daemon } = setup();
  await client.start();
  const bad = async ({
    p,
    code,
    key,
    value,
  }: {
    p: Record<string, unknown>;
    code: string;
    key: 'field' | 'what' | 'gate';
    value: string;
  }) => await assert.rejects(client.call('agent.create', p as never), (e: RpcError) => e.code === code && e.data?.[key] === value);
  await bad({ p: make('x/y'), code: 'bad_request', key: 'field', value: 'name' });
  await bad({ p: make('ok.one'), code: 'bad_request', key: 'field', value: 'name' });
  await bad({ p: make('one', { effort: 'extreme', workspace: 'nowhere' }), code: 'bad_request', key: 'field', value: 'effort' });
  await bad({ p: make('one', { account: 'beta', workspace: 'nowhere' }), code: 'bad_request', key: 'field', value: 'account' });
  await bad({ p: make('one', { workspace: undefined }), code: 'bad_request', key: 'field', value: 'workspace' });
  await bad({ p: make('one', { workspace: 'nowhere' }), code: 'not_found', key: 'what', value: 'workspace' });
  await bad({ p: make('one', { folder: '/nope' }), code: 'bad_request', key: 'field', value: 'folder' });
  await bad({ p: make('auditor'), code: 'refused', key: 'gate', value: 'state' });
  assert.equal(daemon.sessions.has('handline.one'), false);
  client.close();
});

test('agent.options lists the repos, roles, models, efforts, accounts with their login state and each workspace’s default name; an agent is refused', async () => {
  const { client, daemon } = setup();
  await client.start();
  const o = await client.call('agent.options', {});
  assert.deepEqual(
    o.repos.map((r) => r.path),
    daemon.admin.worktrees.repos.map((r) => r.path),
  );
  assert.deepEqual(o.efforts, ['low', 'medium', 'high', 'xhigh', 'max']);
  assert.ok(o.models.includes('opus'));
  assert.ok(o.roles.some((r) => r.name === 'architect' && r.description));
  assert.ok(
    o.roles.every((r) => !r.name.includes('.')),
    'roles are role names, not agent names',
  );
  assert.deepEqual(
    o.accounts.find((a) => a.name === 'gamma'),
    { name: 'gamma', login_state: 'needs_login' },
  );
  assert.equal(o.default_names.w1, 'ada');
  client.close();
  const agent = setup({ role: 'agent' });
  await agent.client.start();
  await assert.rejects(agent.client.call('agent.options', {}), (e: RpcError) => e.gate === 'role');
  agent.client.close();
});

test('agent.create with no name and no role makes the default name with the plain role, and the next default moves on', async () => {
  const { client, daemon } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'operations' && seen.push(e));
  await client.subscribe(['operations']);
  await client.call('agent.create', make('', { role: ' ' }));
  await until(() => seen.some((e) => (e.data as { state: string }).state === 'done'), 'done');
  assert.equal(daemon.sessions.get('handline.ada')?.fx.role, 'Helps with anything in this workspace.');
  assert.equal((await client.call('agent.options', {})).default_names.w1, 'bea');
  client.close();
});

test('the default name runs through every plain name, then ada-2, ada-3, as the daemon does', async () => {
  const { client, daemon } = setup();
  await client.start();
  const any = daemon.sessions.get('handline.architect')!;
  const fill = (names: string[]) => names.forEach((n) => daemon.sessions.set(`handline.${n}`, any));
  const next = async () => (await client.call('agent.options', {})).default_names.w1;
  fill(PLAIN_NAMES.slice(0, 15));
  assert.equal(await next(), 'quin');
  fill(PLAIN_NAMES);
  assert.equal(await next(), 'ada-2');
  fill(['ada-2']);
  assert.equal(await next(), 'ada-3');
  client.close();
});

test('only a founder creates an agent; a daemon that does not list it refuses it', async () => {
  const member = setup({ role: 'member' });
  await member.client.start();
  await assert.rejects(member.client.call('agent.create', make('m')), (e: RpcError) => e.gate === 'role');
  member.client.close();
  const { client, daemon } = setup();
  daemon.knobs.unserve('agent.create');
  await client.start();
  assert.equal(
    client.hello?.methods.some((m) => m.name === 'agent.create'),
    false,
  );
  client.close();
});

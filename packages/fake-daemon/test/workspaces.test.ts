import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError } from '@handline/client';
import { second, setup, until } from '#src/helpers.ts';
import { ALL, applySeeds } from '#src/seeds.ts';
import { RUNNER_NODE } from '#src/usage.ts';

const refusedWith = (code: string, gate?: string) => (e: RpcError) => e.code === code && (gate === undefined || e.gate === gate);
type Client = ReturnType<typeof setup>['client'];
const names = async (client: Client) => (await client.call('workspaces.list', {})).workspaces.map((w) => w.name);
const named = async (client: Client, name: string) => {
  const ws = (await client.call('workspaces.list', {})).workspaces.find((w) => w.name === name);
  assert.ok(ws, `no workspace ${name}`);
  return ws;
};

test('workspace.create starts its lead as agent.create does, and the workspace is listed at its folder', async () => {
  const { client, daemon } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => (e.topic === 'operations' || e.type === 'workspaces.changed') && seen.push(e));
  await client.subscribe(['operations', 'workspaces']);
  const r = await client.call('workspace.create', { name: 'garden', folder: '~/code/garden/src', request_id: 'wc-1' });
  // As the daemon's watcher does when the row is written, so a client lists the new workspace at once.
  await until(() => seen.some((e) => e.type === 'workspaces.changed'), 'workspaces.changed');
  assert.ok((await names(client)).includes('garden'), 'listed before its lead has started');
  await until(() => seen.some((e) => (e.data as { state: string }).state === 'done'), 'done');
  const op = await client.call('operation.get', { operation: r.operation });
  assert.deepEqual([op.kind, op.agent, op.state], ['workspace.create', 'garden', 'done']);
  assert.equal(daemon.sessions.get('garden')?.state, 'idle');
  const ws = await named(client, 'garden');
  assert.deepEqual([ws.folder, ws.lead], ['/Users/me/code/garden', 'garden']);
  // Once its lead is registered the workspace is listed by its agents alone: with its lead gone, it goes.
  daemon.sessions.delete('garden');
  assert.ok(!(await names(client)).includes('garden'), 'gone with its lead');
  client.close();
});

test('workspace.create with no folder makes ~/Handline/<name>; with no name it takes the folder’s, else workspace, the first free', async () => {
  const { client } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'operations' && seen.push(e));
  await client.subscribe(['operations']);
  const made = async (p: Record<string, unknown>, n: number) => {
    await client.call('workspace.create', p);
    await until(() => seen.filter((e) => (e.data as { state: string }).state === 'done').length === n, 'done');
  };
  await made({ request_id: 'wc-blank' }, 1);
  assert.equal((await named(client, 'workspace')).folder, '/Users/me/Handline/workspace');
  await made({ name: ' ', request_id: 'wc-blank-2' }, 2);
  assert.equal((await named(client, 'workspace-2')).folder, '/Users/me/Handline/workspace-2');
  await made({ folder: '~/code/garden', request_id: 'wc-garden' }, 3);
  assert.equal((await named(client, 'garden')).folder, '/Users/me/code/garden');
  client.close();
});

test('workspace.create and folder.clone make their folder under projects_folder, its trailing slash dropped', async () => {
  const { client } = setup();
  await client.start();
  await client.call('setting.set', { key: 'projects_folder', value: '/Volumes/x/' });
  assert.equal((await client.call('settings.get', {})).values.projects_folder, '/Volumes/x');
  const done: Event[] = [];
  client.onEvent((e) => e.topic === 'operations' && (e.data as { state: string }).state === 'done' && done.push(e));
  await client.subscribe(['operations']);
  await client.call('workspace.create', { name: 'orchard', request_id: 'wc-pf' });
  await until(() => done.length === 1, 'done');
  assert.equal((await named(client, 'orchard')).folder, '/Volumes/x/orchard');
  const cloned = (await client.call('folder.clone', { url: 'https://github.com/o/plum.git' })) as { path: string };
  assert.equal(cloned.path, '/Volumes/x/plum');
  client.close();
});

test('workspace.create makes a plain folder, given or new, a git checkout, and refuses the home folder', async () => {
  const { client, daemon } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'operations' && seen.push(e));
  await client.subscribe(['operations']);
  const gitOf = async (name: string) => (await named(client, name)).folders.map((f) => [f.path, f.git]);
  await client.call('workspace.create', { name: 'fresh', request_id: 'wc-fresh' });
  await client.call('workspace.create', { name: 'recipes', folder: '/Users/me/Documents/notes/', request_id: 'wc-plain' });
  await until(() => seen.filter((e) => (e.data as { state: string }).state === 'done').length === 2, 'done');
  assert.deepEqual(await gitOf('fresh'), [['/Users/me/Handline/fresh', true]]);
  assert.deepEqual(await gitOf('recipes'), [['/Users/me/Documents/notes', true]]);
  assert.deepEqual(
    [daemon.sessions.get('recipes')?.fx.worktree, daemon.sessions.get('recipes')?.fx.branch],
    ['/Users/me/Documents/notes.recipes', 'agent/recipes'],
  );
  // Another workspace's folder fails the operation and stays plain.
  await client.call('workspace.create', { name: 'taken', folder: '/Users/me/Documents/recipe-site', request_id: 'wc-taken' });
  await until(() => seen.filter((e) => (e.data as { state: string }).state === 'failed').length === 1, 'failed');
  assert.ok((await gitOf('handline')).some(([p, git]) => p === '/Users/me/Documents/recipe-site' && !git));
  for (const folder of ['~', '/Users', '/'])
    await assert.rejects(
      client.call('workspace.create', { name: 'home', folder, request_id: `wc-home-${folder}` }),
      refusedWith('refused', 'state'),
    );
  client.close();
});

test('workspace.create refuses a bad name, a taken one and a missing folder, before any operation', async () => {
  const { client } = setup();
  await client.start();
  const make = (name: string, folder = '/work/handline') => client.call('workspace.create', { name, folder, request_id: `wc-${name}` });
  await assert.rejects(make('a.b'), (e: RpcError) => e.code === 'bad_request' && e.data?.field === 'name');
  await assert.rejects(make('handline'), refusedWith('refused', 'state'));
  await assert.rejects(make('nothing', '/nowhere'), refusedWith('not_found'));
  client.close();
});

test('workspace.create refuses unknown and foreign account pins before registering a lead', async (t) => {
  const { client, daemon, net } = setup();
  const person = daemon.people.add({ display_name: 'Another Person', role: 'member' });
  const member = second(daemon, net, { role: 'member', person });
  t.after(() => {
    client.close();
    member.close();
  });
  await Promise.all([client.start(), member.start()]);
  await member.call('account.add', { account: 'member-codex', vendor: 'codex', request_id: 'add-member-codex' });
  const initial = await names(client);
  await assert.rejects(client.call('workspace.create', { name: 'garden', account: 'unknown' }), {
    code: 'not_found',
    data: { code: 'not_found', what: 'account', name: 'unknown' },
  });
  await assert.rejects(client.call('workspace.create', { name: 'garden', account: 'member-codex' }), refusedWith('refused', 'role'));
  assert.deepEqual(await names(client), initial);
  assert.equal(daemon.sessions.has('garden'), false);
});

test('workspace.create prefers Claude on the target machine, then the first signed-in Codex account by name', async (t) => {
  const { client, daemon } = setup();
  t.after(() => client.close());
  await client.start();
  daemon.accounts.usageMoved('alpha', { login_state: 'needs_login' });
  daemon.accounts.usageMoved('beta', { login_state: 'needs_login', machines: [] });
  daemon.accounts.add({ name: 'later-codex', vendor: 'codex' });
  daemon.accounts.add({ name: 'first-codex', vendor: 'codex' });
  daemon.accounts.add({ name: 'blocked-codex', vendor: 'codex' });
  daemon.accounts.stall('blocked-codex', { reason: 'no credits' });
  daemon.admin.lend({ id: 'd-studio', name: 'Studio', kind: 'mac', on: true });
  daemon.accounts.add({ name: 'runner-codex', vendor: 'codex', login_state: 'needs_login', machines: [RUNNER_NODE] });
  const make = async (name: string, machine?: string) => {
    await client.call('workspace.create', { name, machine });
    await until(() => daemon.sessions.get(name)?.state === 'idle', 'lead started');
    return client.call('agent.get', { agent: name });
  };
  const codex = await make('garden');
  assert.equal(codex.account, 'first-codex');
  assert.equal(codex.settings?.model, '');
  assert.equal(daemon.sessions.get('garden')?.settings.vendor, 'codex');

  daemon.accounts.usageMoved('alpha', { login_state: 'ok' });
  await client.call('setting.set', { key: 'default_model_codex', value: 'gpt-5.4' });
  const claude = await make('orchard');
  assert.equal(claude.account, null);
  assert.equal(claude.settings?.model, 'sonnet');
  assert.equal(daemon.sessions.get('orchard')?.settings.vendor, 'claude');

  const runner = await make('runner', RUNNER_NODE);
  assert.equal(runner.account, 'runner-codex');
  assert.equal(runner.settings?.model, 'gpt-5.4');
});

test('workspace.create retries a registered lead without replacing its signed-out pin or settings', async (t) => {
  const { client, daemon } = setup();
  t.after(() => client.close());
  await client.start();
  daemon.accounts.add({ name: 'signed-out-codex', vendor: 'codex', login_state: 'needs_login' });
  await client.call('setting.set', { key: 'default_model_codex', value: 'gpt-5.4' });
  await client.call('setting.set', { key: 'default_effort_codex', value: 'high' });
  daemon.work.failStart.set('garden', 'could not start the lead');
  const failed = await client.call('workspace.create', { name: 'garden', account: 'signed-out-codex', folders: ['~/Documents/notes'] });
  await until(() => daemon.work.workspaceStartFailed('garden'), 'registered lead start failure');
  assert.equal((await client.call('operation.get', { operation: failed.operation })).state, 'failed');
  const original = await named(client, 'garden');
  const lead = await client.call('agent.get', { agent: 'garden' });
  assert.equal(lead.account, 'signed-out-codex');
  assert.equal(lead.settings?.model, 'gpt-5.4');
  assert.equal(lead.settings?.effort, 'high');

  daemon.work.failStart.delete('garden');
  const clash = await client.call('workspace.create', { name: 'garden', folders: ['/work/docs-site'] });
  await until(() => daemon.work.workspaceStartFailed('garden'), 'registered lead retained after folder clash');
  assert.equal((await client.call('operation.get', { operation: clash.operation })).result?.registered, true);
  await client.call('setting.set', { key: 'default_model_codex', value: 'gpt-5.5' });
  await client.call('setting.set', { key: 'default_effort_codex', value: 'medium' });
  const retried = await client.call('workspace.create', { name: 'garden', account: 'unregistered' });
  await until(() => daemon.sessions.get('garden')?.state === 'idle', 'retried lead started');
  assert.equal((await client.call('operation.get', { operation: retried.operation })).state, 'done');
  const after = await client.call('agent.get', { agent: 'garden' });
  assert.equal(after.account, lead.account);
  assert.deepEqual(after.settings, lead.settings);
  const workspace = await named(client, 'garden');
  assert.equal(workspace.key, original.key);
  assert.deepEqual(workspace.folders, original.folders);
  assert.equal(daemon.admin.worktrees.rows.filter((row) => row.owner === 'garden').length, 1);
});

test('workspace.create keeps a role and base as the lead’s first versions, and refuses an empty one or a control character', async () => {
  const { client, daemon } = setup();
  await client.start();
  const make = (p: Record<string, unknown>, id: string) =>
    client.call('workspace.create', { name: 'garden', folder: '/Users/me/code/garden', request_id: id, ...p });
  for (const [p, field] of [
    [{ role: ' ' }, 'role'],
    [{ base: 'a\u0007b' }, 'base'],
    [{ role: 7 }, 'role'],
  ] as const)
    await assert.rejects(make(p, `wc-${field}`), (e: RpcError) => e.code === 'bad_request' && e.data?.field === field);
  assert.equal(daemon.sessions.has('garden'), false);
  await make({ role: '# garden lead\n\tplans', base: 'tidy' }, 'wc-ok');
  const ctx = await client.call('agent.context', { agent: 'garden' });
  assert.deepEqual([ctx.role?.text, ctx.base?.text], ['# garden lead\n\tplans', 'tidy']);
  client.close();
});

test('a folder another workspace has fails the operation, and the name stays free', async () => {
  const { client, daemon } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'operations' && seen.push(e));
  await client.subscribe(['operations']);
  await client.call('workspace.create', { name: 'garden', folder: '/Users/me/code/garden', request_id: 'wc-1' });
  await until(() => seen.some((e) => (e.data as { state: string }).state === 'done'), 'first');
  const r = await client.call('workspace.create', { name: 'garden-two', folder: '/Users/me/code/garden', request_id: 'wc-2' });
  await until(() => seen.some((e) => (e.data as { state: string }).state === 'failed'), 'failed');
  const op = await client.call('operation.get', { operation: r.operation });
  assert.deepEqual(
    [op.message, op.result],
    ['/Users/me/code/garden is the folder of workspace garden', { agent: 'garden-two/lead', registered: false }],
  );
  assert.equal(daemon.sessions.has('garden-two'), false);
  const seeded = await client.call('workspace.create', { name: 'again', folder: '/work/handline', request_id: 'wc-3' });
  await until(() => seen.filter((e) => (e.data as { state: string }).state === 'failed').length === 2, 'seeded folder');
  assert.equal(
    (await client.call('operation.get', { operation: seeded.operation })).message,
    '/work/handline is the folder of workspace handline',
  );
  client.close();
});

test('workspace.set renames by key or name while its agents run, and keeps the keys', async () => {
  const { client, daemon } = setup();
  await client.start();
  const events: Event[] = [];
  client.onEvent((e) => e.topic === 'workspaces' && events.push(e));
  await client.subscribe(['workspaces']);
  const ws = await named(client, 'handline');
  daemon.sessions.get('handline.auditor')!.open = true;
  await client.call('workspace.set', { workspace: ws.key, name: 'hl', request_id: 'ws-2' });
  assert.ok((await names(client)).includes('hl'));
  assert.equal((await named(client, 'hl')).key, ws.key);
  assert.ok(daemon.sessions.has('handline.auditor'), 'keys do not change');
  await until(() => events.some((e) => e.type === 'workspaces.changed'), 'workspaces.changed');
  await assert.rejects(client.call('workspace.set', { workspace: 'handline', name: 'x', request_id: 'ws-3' }), refusedWith('not_found'));
  await assert.rejects(
    client.call('workspace.create', { name: 'handline', folder: '/work/docs-site', request_id: 'wc-old' }),
    refusedWith('refused', 'state'),
  );
  const same = await client.call('workspace.set', { workspace: 'hl', name: 'hl', request_id: 'ws-4' });
  assert.equal(same.said, 'hl is its name already.');
  client.close();
});

test('workspace.create numbers a name another folder’s workspace has, and refuses it with none or that workspace’s own folder', async () => {
  const { client } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'operations' && seen.push(e));
  await client.subscribe(['operations']);
  for (const folder of [undefined, '/work/docs-site', '/work/handline/src'])
    await assert.rejects(
      client.call('workspace.create', { name: 'handline', folder, request_id: `wc-${folder}` }),
      (e: RpcError) => e.code === 'refused' && e.gate === 'state' && e.message === 'workspace handline exists already',
    );
  const r = await client.call('workspace.create', { name: 'handline', folder: '/Users/me/code/garden', request_id: 'wc-2' });
  await until(() => seen.some((e) => (e.data as { state: string }).state === 'done'), 'done');
  assert.equal((await client.call('operation.get', { operation: r.operation })).agent, 'handline-2');
  assert.equal((await named(client, 'handline-2')).folder, '/Users/me/code/garden');
  client.close();
});

test('workspace.delete refuses held work, then closes a running agent, retires every agent and the workspace goes', async () => {
  const { client, daemon } = setup();
  await client.start();
  await client.call('workspace.create', { name: 'garden', folder: '/Users/me/code/garden', request_id: 'wc-1' });
  await until(() => daemon.sessions.get('garden')?.state === 'idle', 'lead up');
  const lead = daemon.sessions.get('garden')!;
  lead.open = true;
  daemon.held.set('garden', [{ path: '/Users/me/code/garden.garden', files_changed: 2, commits_ahead: 1 }]);
  await assert.rejects(client.call('workspace.delete', { workspace: 'garden', request_id: 'wd-2' }), refusedWith('refused', 'dirty'));
  await assert.rejects(
    client.call('workspace.delete', { workspace: 'garden', worktree: 'keep' as 'save', request_id: 'wd-3' }),
    (e: RpcError) => e.code === 'bad_request' && e.data?.field === 'worktree',
  );
  const r = await client.call('workspace.delete', { workspace: 'garden', worktree: 'save', request_id: 'wd-4' });
  assert.equal(r.said, 'garden is deleted.');
  assert.equal(daemon.sessions.has('garden'), false);
  assert.ok(!(await names(client)).includes('garden'));
  client.close();
});

test('a workspace holds several folders, git or plain, and agent.create puts an agent in one of them', async () => {
  const { client } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'operations' && seen.push(e));
  await client.subscribe(['operations']);
  const ws = await named(client, 'handline');
  assert.deepEqual(
    ws.folders.map((f) => [f.name, f.git, f.default]),
    [
      ['handline', true, true],
      ['docs-site', true, false],
      ['recipe-site', false, false],
    ],
  );
  const r = await client.call('agent.create', {
    workspace: ws.key,
    name: 'writer',
    role: 'implementer',
    folder: '/work/docs-site',
    request_id: 'ac-1',
  });
  await until(
    () => seen.some((e) => (e.data as { id: string; state: string }).id === r.operation && (e.data as { state: string }).state === 'done'),
    'created',
  );
  await assert.rejects(
    client.call('agent.create', {
      workspace: ws.key,
      name: 'auditor',
      role: 'r',
      folder: '/Users/me/Documents/recipe-site',
      request_id: 'ac-2',
    }),
    refusedWith('refused', 'state'),
  );
  const agents = (await client.call('agents.list', {})).agents;
  assert.equal(agents.find((a) => a.key === 'handline.writer')?.folder, '/work/docs-site');
  assert.equal(agents.find((a) => a.key === 'handline.auditor')?.folder, '/work/handline', 'a refused create moves no one');
  await assert.rejects(
    client.call('workspace.set', { workspace: ws.key, remove_folder: '/work/docs-site', request_id: 'ws-f1' }),
    refusedWith('refused', 'state'),
  );
  await client.call('workspace.set', { workspace: ws.key, remove_folder: '/Users/me/Documents/recipe-site', request_id: 'ws-f2' });
  await client.call('workspace.set', { workspace: ws.key, add_folder: '/Users/me/Documents/recipe-site', request_id: 'ws-f3' });
  assert.equal((await named(client, 'handline')).folders.length, 3);
  client.close();
});

test("setting.set keeps a workspace's icon or tint, lists them while set, a reset clears them, and a bad one is refused", async () => {
  const { client } = setup();
  await client.start();
  let changed = 0;
  client.onEvent((e) => e.type === 'workspaces.changed' && changed++);
  await client.subscribe(['workspaces']);
  const look = async () => {
    const ws = await named(client, 'handline');
    return [ws.icon, ws.tint];
  };
  const set = (key: 'icon' | 'tint', value: unknown, id: string) =>
    client.call('setting.set', { key, workspace: 'handline', ...(value === null ? { reset: true } : { value }), request_id: id });
  assert.deepEqual(await look(), [undefined, undefined]);
  await set('icon', 'rocket-2', 'wl-1');
  await set('tint', 0, 'wl-2');
  assert.deepEqual(await look(), ['rocket-2', 0]);
  await until(() => changed === 2, 'workspaces.changed for each');
  assert.match((await set('icon', 'rocket-2', 'wl-3')).said ?? '', /so already/);
  await set('icon', null, 'wl-4');
  await set('tint', null, 'wl-5');
  assert.deepEqual(await look(), [undefined, undefined]);
  await until(() => changed === 4, 'workspaces.changed for the clear');
  for (const [key, value] of [
    ['icon', 'Rocket'],
    ['icon', 'a'.repeat(33)],
    ['icon', 3],
    ['tint', 6],
    ['tint', -1],
    ['tint', 1.5],
    ['tint', '2'],
  ] as const)
    await assert.rejects(set(key, value, `wl-bad-${key}-${value}`), (e: RpcError) => e.code === 'bad_request' && e.data?.field === 'value');
  assert.equal(changed, 4);
  client.close();
});

test('workspace.create and folder.clone on a lent machine: an On one takes it and lists the workspace there, an Off or unknown one is refused', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.admin.lend({ id: 'd-studio', name: 'Studio', kind: 'mac', on: true });
  daemon.admin.lend({ id: 'd-air', name: 'Air', kind: 'mac', on: false });
  await client.call('workspace.create', { name: 'far', machine: 'n-d-studio', request_id: 'wm-1' });
  assert.equal((await named(client, 'far')).machine, 'n-d-studio');
  await assert.rejects(
    client.call('workspace.create', { name: 'off', machine: 'n-d-air', request_id: 'wm-2' }),
    refusedWith('refused', 'state'),
  );
  await assert.rejects(
    client.call('workspace.create', { name: 'gone', machine: 'n-nope', request_id: 'wm-3' }),
    refusedWith('refused', 'state'),
  );
  assert.ok(!(await names(client)).includes('off'));
  const c = await client.call('folder.clone', { url: 'https://github.com/x/tool.git', machine: 'n-d-studio' });
  assert.equal(c.path, `${daemon.admin.projectsFolder()}/tool`);
  await assert.rejects(
    client.call('folder.clone', { url: 'https://github.com/x/tool2.git', machine: 'n-d-air' }),
    refusedWith('refused', 'state'),
  );
  client.close();
});

test('workspace.move: an unknown machine is not_found; a target on another version, or an Off or offline one, the target or the workspace own (offline under a minute), is refused and it stays', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.admin.lend({ id: 'd-mini', name: 'Mini', kind: 'mac', on: true });
  daemon.admin.lend({ id: 'd-air', name: 'Air', kind: 'mac', on: false });
  daemon.admin.lend({ id: 'd-studio', name: 'Studio', kind: 'mac', on: true, connected: false });
  const move = (workspace: string, machine: string) =>
    client.call('workspace.move', { workspace, machine, request_id: `mv-${workspace}-${machine}` });
  const why = (reason: string) => (e: RpcError) => e.code === 'refused' && e.gate === 'state' && e.message === reason;
  await assert.rejects(
    move('handline', 'n-nope'),
    (e: RpcError) => e.code === 'not_found' && e.data?.what === 'machine' && e.data?.name === 'n-nope',
  );
  await assert.rejects(move('handline', 'm-fake'), why('handline is on mac already.'));
  await assert.rejects(move('handline', 'n-d-air'), why('Air is set to Off: handline can move there when it is back.'));
  await assert.rejects(move('handline', 'n-d-studio'), why('Studio is offline: handline can move there when it is back.'));
  daemon.admin.lend({ id: 'd-old', name: 'MacBook', kind: 'mac', on: true, lent: { version: '0.41.0' } });
  const runs = 'MacBook runs Handline 0.41.0, too old for this main computer: update it to take work.';
  await assert.rejects(move('handline', 'n-d-old'), why(runs));
  assert.equal((await named(client, 'handline')).machine, 'm-fake');
  daemon.spaces.putOn('handline', 'n-d-air');
  await assert.rejects(move('handline', 'n-d-mini'), why('Air is set to Off: move handline when it is back.'));
  daemon.spaces.putOn('handline', 'n-d-gone');
  await assert.rejects(move('handline', 'm-fake'), why('n-d-gone is offline: move handline when it is back.'));
  daemon.spaces.putOn('handline', 'n-d-studio');
  await assert.rejects(
    move('handline', 'm-fake'),
    why('Studio went offline under a minute ago: move handline again in a minute, or when it is back.'),
  );
  assert.equal((await named(client, 'handline')).machine, 'n-d-studio');
  daemon.spaces.putOn('handline', 'n-d-mini');
  assert.equal(
    (await move('handline', 'm-fake')).said,
    "handline moved to mac: its agents' next sessions start there from their handoffs, and its folder on Mini is removed once the first has started.",
  );
  assert.equal((await named(client, 'handline')).machine, 'm-fake');
  client.close();
});

test('workspace.move tells nodes.changed as well as workspaces.changed, since node.status counts the workspaces on each machine', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.admin.lend({ id: 'd-mini', name: 'Mini', kind: 'mac', on: true });
  const types: string[] = [];
  client.onEvent((e) => types.push(e.type));
  await client.subscribe(['nodes', 'workspaces']);
  await client.call('workspace.move', { workspace: 'handline', machine: 'n-d-mini', request_id: 'mv-nodes' });
  await until(() => types.includes('nodes.changed') && types.includes('workspaces.changed'), 'both topics told');
  client.close();
});

test('workspace.move holds the move open on workspaces.list: its stage and the machine it goes to, absent before', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.admin.lend({ id: 'd-mini', name: 'Mini', kind: 'mac', on: true });
  assert.equal((await named(client, 'handline')).moving, undefined);
  await client.call('workspace.move', { workspace: 'handline', machine: 'n-d-mini', request_id: 'mv-held' });
  const { moving } = await named(client, 'handline');
  assert.deepEqual([moving?.stage, moving?.to, moving?.waiting], ['wait', 'n-d-mini', ['bob']]);
  client.close();
});

test('workspace.move off a machine offline over a minute takes it from its remote, naming a folder with none; a main folder with none is refused', async () => {
  const { client, daemon } = setup();
  await client.start();
  const ago = new Date(Date.now() - 12 * 60_000).toISOString();
  daemon.admin.lend({ id: 'd-mba', name: 'MacBook Air', kind: 'mac', on: true, connected: false, lent: { online: false, last_seen: ago } });
  daemon.admin.lend({ id: 'd-studio', name: 'Studio', kind: 'mac', on: true, connected: false });
  const move = (workspace: string, machine: string, n: string) =>
    client.call('workspace.move', { workspace, machine, request_id: `mo-${n}` });
  daemon.spaces.putOn('handline', 'n-d-mba');
  await assert.rejects(
    move('handline', 'n-d-studio', '1'),
    (e: RpcError) => e.code === 'refused' && e.message === 'Studio is offline: handline can move there when it is back.',
  );
  daemon.admin.lend({ id: 'd-old', name: 'MacBook', kind: 'mac', on: true, lent: { version: '0.41.0' } });
  await assert.rejects(
    move('handline', 'n-d-old', '4'),
    (e: RpcError) => e.code === 'refused' && e.message.startsWith('MacBook runs Handline 0.41.0, too old for this main computer: '),
  );
  assert.equal((await named(client, 'handline')).machine, 'n-d-mba');
  const r = await move('handline', 'm-fake', '2');
  assert.equal(
    r.said,
    "handline moved to mac from its remote: its agents' next sessions start there from their handoffs and their branches' last pushed " +
      'commits. Work not pushed from MacBook Air stays there. /Users/me/Documents/recipe-site has no remote, so it stays on MacBook Air.',
  );
  assert.equal((await named(client, 'handline')).machine, 'm-fake');
  await client.call('workspace.create', { name: 'garden', folder: '~/code/garden', request_id: 'mo-c' });
  daemon.spaces.putOn('garden', 'n-d-mba');
  await assert.rejects(
    move('garden', 'm-fake', '3'),
    (e: RpcError) => e.code === 'refused' && e.message === 'garden has no remote: its only copy is on MacBook Air.',
  );
  assert.equal((await named(client, 'garden')).machine, 'n-d-mba');
  client.close();
});

test('workspace.create keeps folders and setups before its lead starts, and refuses overlapping folders or a wrong setup', async () => {
  const { client } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'operations' && seen.push(e));
  await client.subscribe(['operations']);
  const api = '/Users/me/code/shop-api';
  const web = '/Users/me/code/shop-web';
  const bad = async (p: Record<string, unknown>, field: string) =>
    assert.rejects(
      client.call('workspace.create', { name: 'shop', folder: api, request_id: `wc-${field}`, ...p }),
      (e: RpcError) => refusedWith('bad_request')(e) && (e.data as { field?: string } | undefined)?.field === field,
    );
  await bad({ folders: [`${api}/src`] }, 'folders');
  await bad({ folders: [web, web] }, 'folders');
  await bad({ folders: [web], setups: { '/Users/me/code/nope': { script: 'x' } } }, 'setups');
  await bad({ setups: { [api]: { copy: ['../out'] } } }, 'setups');
  await bad({ setups: { [api]: 'pnpm install' } }, 'setups');
  await bad({ setups: { [api]: { copy: ['.env', '.env'] } } }, 'setups');
  await assert.rejects(client.call('workspace.create', { name: 'shop', folder: api, folders: ['/nowhere'] }), refusedWith('not_found'));
  assert.ok(!(await names(client)).includes('shop'), 'a refused create makes nothing');
  await client.call('workspace.create', {
    name: 'shop',
    folder: api,
    folders: [web],
    setups: { [api]: { script: ' pnpm i ', copy: ['.env'] }, [web]: { copy: ['.env.local'] } },
    request_id: 'wc-shop',
  });
  await until(() => seen.some((e) => (e.data as { state: string }).state === 'done'), 'done');
  assert.deepEqual(
    (await named(client, 'shop')).folders.map((f) => f.path),
    [api, web],
  );
  const repos = (await client.call('repos.list', {})).repos;
  assert.deepEqual(repos.find((r) => r.path === api)?.setup.script, 'pnpm i');
  assert.deepEqual(repos.find((r) => r.path === web)?.setup.copy, ['.env.local']);
  client.close();
});

test('repo.set and repos.list take every git folder of a workspace, an added one too, and not a plain one', async () => {
  const { client, daemon } = setup();
  await client.start();
  const ws = await named(client, 'handline');
  const web = '/Users/me/code/shop-web';
  await client.call('workspace.set', { workspace: ws.key, add_folder: web, request_id: 'ws-add' });
  await client.call('repo.set', { path: web, copy: ['.env'], request_id: 'rs-1' });
  assert.deepEqual((await client.call('repos.list', {})).repos.find((r) => r.path === web)?.setup.copy, ['.env']);
  await assert.rejects(
    client.call('repo.set', { path: '/Users/me/Documents/recipe-site', copy: ['.env'], request_id: 'rs-2' }),
    refusedWith('not_found'),
  );
  // A seeded workspace's made-up folder is no folder on this machine, so it is no repo.
  applySeeds(daemon, ALL);
  assert.ok(!(await client.call('repos.list', {})).repos.some((r) => r.path.startsWith('/fake/')), 'made-up folders are not repos');
  await client.call('workspace.set', { workspace: ws.key, remove_folder: web, request_id: 'ws-rm' });
  assert.ok(!(await client.call('repos.list', {})).repos.some((r) => r.path === web), 'gone with its workspace folder');
  client.close();
});

test('repos.chats lists a folder’s chats, and workspace.create with a carry is bringing_in until its lead is up', async () => {
  const { client } = setup();
  await client.start();
  const { chats } = await client.call('repos.chats', { path: '/Users/me/code/shop-api' });
  assert.deepEqual(
    chats.map((c) => [c.id, c.title, c.carry]),
    [
      ['c0a1', 'Fix the checkout total', true],
      ['c0a2', null, true],
      ['c0a3', 'Orders export', false],
    ],
  );
  assert.deepEqual((await client.call('repos.chats', { path: '/Users/me/code/garden' })).chats, []);
  await assert.rejects(client.call('repos.chats', { path: 'garden' }), refusedWith('bad_request'));
  for (const carry of [{ chats: ['c0a1'] }, { chats: [], team: true }, { chats: ['nope'], team: true }]) {
    await assert.rejects(
      client.call('workspace.create', { name: 'shop', carry: carry as { chats: string[]; team: boolean }, request_id: 'wc-bad' }),
      refusedWith('bad_request'),
    );
  }
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'operations' && seen.push(e));
  await client.subscribe(['operations']);
  await client.call('workspace.create', {
    name: 'shop',
    folder: '/Users/me/code/shop-api',
    carry: { chats: ['c0a1', 'c0a2'], team: true },
    request_id: 'wc-carry',
  });
  assert.equal((await named(client, 'shop')).bringing_in, true);
  await until(() => seen.some((e) => (e.data as { state: string }).state === 'done'), 'done');
  assert.equal((await named(client, 'shop')).bringing_in, undefined);
  client.close();
});

test('workspace.move.cancel ends a move in its wait stage and puts the workspace back; none under way or one past waiting is refused', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.admin.lend({ id: 'd-mini', name: 'Mini', kind: 'mac', on: true });
  const cancel = () => client.call('workspace.move.cancel', { workspace: 'handline', request_id: `mv-cancel-${Math.random()}` });
  const why = (reason: string) => (e: RpcError) => e.code === 'refused' && e.gate === 'state' && e.message === reason;
  await assert.rejects(cancel(), why('handline is not moving.'));
  await client.call('workspace.move', { workspace: 'handline', machine: 'n-d-mini', request_id: 'mv-to-cancel' });
  assert.equal((await named(client, 'handline')).machine, 'n-d-mini');
  assert.deepEqual(await cancel(), { accepted: true });
  const back = await named(client, 'handline');
  assert.deepEqual([back.machine, back.moving], ['m-fake', undefined]);
  assert.deepEqual(
    [back.last_action?.state, back.last_action?.said],
    ['cancelled', 'The move of handline was cancelled, so it stays where it was.'],
  );
  await assert.rejects(cancel(), why('handline is not moving.'));
  await client.call('workspace.move', { workspace: 'handline', machine: 'n-d-mini', request_id: 'mv-past' });
  await new Promise((r) => setTimeout(r, 2700)); // the wait stage is held 2.5 s
  assert.equal((await named(client, 'handline')).moving?.stage, 'clone');
  await assert.rejects(cancel(), why('handline is past waiting for its agents, so its move can no longer be cancelled.'));
  client.close();
});

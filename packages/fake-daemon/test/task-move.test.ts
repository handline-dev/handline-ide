import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import type { AgentRef } from '@handline/contract';
import { applySeeds } from '#src/seeds.ts';
import { second, setup, until } from '#src/helpers.ts';
import { FakeTaskMoves } from '#src/taskmovestore.ts';

const TASK = 1684;

test('a failed move belongs to its holder', () => {
  const moves = new FakeTaskMoves();
  moves.begin(TASK, 'target', { holder: 'worker' });
  assert.ok(moves.visible(TASK, 'other'));
  moves.end(TASK, { state: 'failed', said: 'offline' });
  assert.ok(moves.visible(TASK, 'worker'));
  assert.equal(moves.visible(TASK, 'other'), undefined);
  assert.equal(moves.agentLast('other', TASK), undefined);
  assert.ok(moves.agentLast('worker', TASK));
  moves.begin(TASK, 'target', { holder: 'worker' });
  moves.end(TASK, { state: 'done', said: '' });
  assert.equal(moves.visible(TASK, 'other')?.state, 'done');
});

async function started(from = 'm-fake') {
  const { client, daemon, net } = setup();
  applySeeds(daemon, 'devices');
  daemon.tasks.place(TASK, from);
  daemon.tasks.deviceMoves.stepMs = 1;
  await client.start();
  const get = () => client.call('task.get', { task: TASK });
  const move = (to: string, request_id: string, source = from) => client.call('task.move', { task: TASK, from: source, to, request_id });
  const ended = async () => {
    await until(() => daemon.tasks.deviceMoves.last(TASK)?.state !== 'running');
    return get();
  };
  return { client, daemon, net, get, move, ended };
}

test('task places lists available machines and reflects a move in progress', async () => {
  const { client, daemon, move } = await started();
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.row.online !== false)!.node;
  daemon.admin.shares.set({ key: 'share', node: to }, 'team', daemon.admin.personOfNode(to)!);
  daemon.tasks.deviceMoves.stepMs = 100;
  const before = await client.call('task.places', { task: TASK });
  assert.equal(before.can_move, true);
  assert.ok(before.places.some((p) => p.node === 'm-fake'));
  assert.ok(before.places.some((p) => p.node === to && p.shared));
  assert.ok(before.shared && before.places.some((p) => p.node === before.shared));
  await assert.rejects(client.call('task.places', { task: 0 }), (e: RpcError) => e.code === 'bad_request');
  await assert.rejects(client.call('task.places', { task: 999999 }), (e: RpcError) => e.code === 'not_found');
  await move(to, 'places-move');
  assert.equal((await client.call('task.places', { task: TASK })).can_move, false);
  client.close();
});

test('task places shortens an old device version without changing the refusal', async () => {
  const { client, daemon, move } = await started();
  const machine = [...daemon.admin.lent.values()].find((node) => node.node !== 'm-fake' && node.row.online !== false)!;
  daemon.admin.shares.set({ key: 'share', node: machine.node }, 'team', daemon.admin.personOfNode(machine.node)!);
  machine.row.version = '0.41.0';
  const places = await client.call('task.places', { task: TASK });
  assert.equal(places.places.find((place) => place.node === machine.node)?.unavailable_reason, 'Too old for new tasks');
  await assert.rejects(move(machine.node, 'old-version'), /too old for this main computer/);
  client.close();
});

test('an agent cannot read task places even when the source is offline', async () => {
  const { client, daemon } = setup({ role: 'agent' });
  applySeeds(daemon, 'devices');
  daemon.tasks.place(TASK, 'n-gone');
  await client.start();
  await assert.rejects(client.call('task.places', { task: TASK }), (e: RpcError) => e.code === 'refused' && e.gate === 'role');
  client.close();
});

test('a move runs as one action and changes the machine only when it ends', async () => {
  const { client, daemon, get, move, ended } = await started();
  daemon.tasks.deviceMoves.stepMs = 20;
  assert.deepEqual((await get()).runs_on, { person: 'p1', device: 'm-fake' });
  const stages: string[] = [];
  client.onEvent((e) => e.type === 'task.changed' && stages.push((e.data as { last_action?: { stage: string } }).last_action?.stage ?? ''));
  await client.subscribe(['tasks']);
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.row.online !== false)!.node;
  daemon.admin.shares.set({ key: 'share', node: to }, 'team', daemon.admin.personOfNode(to)!);
  const agentOn = async () => (await client.call('agents.list', {})).agents.find((x) => x.task?.id === TASK)?.node;
  assert.equal(await agentOn(), 'm-fake');
  const first = await move(to, 'r1');
  assert.equal(first.action.kind, 'task_move');
  assert.equal(first.action.target, to);
  assert.deepEqual((await move(to, 'r1')).action, first.action); // a resend repeats nothing
  await assert.rejects(
    move(to, 'r2'),
    (e: RpcError) => e.code === 'refused' && e.gate === 'state' && e.message === 'the task is moving already',
  );
  assert.equal((await get()).device, 'm-fake');
  const done = await ended();
  assert.equal(done.last_action?.state, 'done');
  assert.equal(done.device, to);
  assert.equal(done.runs_on?.device, to);
  assert.equal(await agentOn(), to);
  assert.match(done.comments.at(-1)!.text, /^Moved from mac to .* Uncommitted edits came along from mac\.$/);
  await until(() => stages.includes('done'));
  assert.deepEqual([...new Set(stages)], ['copying', 'starting', 'done']);
  await client.call('action.dismiss', { action: first.action.id, request_id: 'd1' });
  assert.equal((await get()).last_action, undefined);
  client.close();
});

test('a move says what became of the uncommitted edits', async () => {
  const many = ['.env', 'a', 'b', 'c', 'd', 'e'];
  for (const [edits, said] of [
    [{ carried: false, left: [] }, 'There were no uncommitted edits to carry.'],
    [
      { carried: true, left: many },
      'Uncommitted edits came along from mac except ".env", "a", "b", "c", "d" and 1 more, which stay there.',
    ],
    [{ carried: false, left: ['.env'] }, 'Uncommitted edits ".env" stay on mac.'],
    [null, 'Uncommitted edits stay on mac.'],
  ] as const) {
    const { client, daemon, move, ended } = await started();
    const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.row.online !== false)!.node;
    daemon.admin.shares.set({ key: 'share', node: to }, 'team', daemon.admin.personOfNode(to)!);
    daemon.tasks.deviceMoves.edits = edits && { carried: edits.carried, left: [...edits.left] };
    await move(to, 'r1');
    const done = await ended();
    assert.ok(done.last_action?.said?.endsWith(` ${said}`), done.last_action?.said ?? '');
    assert.equal(done.comments.at(-1)!.text, done.last_action?.said);
    client.close();
  }
});

test('a failed move keeps the machine and says why; a new request tries again', async () => {
  const { client, daemon, move, ended } = await started();
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.row.online !== false)!.node;
  daemon.admin.shares.set({ key: 'share', node: to }, 'team', daemon.admin.personOfNode(to)!);
  daemon.tasks.deviceMoves.failNext = 'it is still working';
  const { action } = await move(to, 'r1');
  const failed = await ended();
  assert.equal(failed.last_action?.said, 'it is still working');
  assert.equal(failed.device, 'm-fake');
  const row = daemon.tasks.find(TASK);
  const acting = row.acting;
  row.acting = 'another-agent';
  assert.equal((await client.call('task.get', { task: TASK })).last_action, undefined);
  row.acting = acting;
  await assert.rejects(client.call('action.cancel', { id: action.id, request_id: 'c1' }), /Already failed/);
  await move(to, 'r2');
  assert.equal((await ended()).device, to);
  client.close();
});

test('a move is refused for a stale source, the same machine and a machine that is not shared', async () => {
  const { client, daemon, move, ended } = await started();
  // The first press on the device it is on records the choice; a second has nothing to do.
  await move('m-fake', 'r0');
  assert.equal((await ended()).device, 'm-fake');
  await assert.rejects(move('m-fake', 'r1'), /already on that machine/);
  await assert.rejects(move('n-none', 'r2', 'n-old'), /moved already/);
  const theirs = [...daemon.admin.lent.values()].find((n) => daemon.admin.personOfNode(n.node) !== 'p1');
  if (theirs) await assert.rejects(move(theirs.node, 'r3'), /not shared with you/);
  client.close();
});

test("another person's take over of an offline machine's task hands it to their own seat of the agent", async () => {
  const { daemon, net } = setup();
  applySeeds(daemon, 'devices');
  daemon.tasks.place(TASK, 'n-gone');
  daemon.tasks.deviceMoves.stepMs = 1;
  const client = second(daemon, net, { role: 'member', person: 'p2' });
  await client.start();
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.row.online !== false)!.node;
  daemon.admin.shares.set({ key: 'share', node: to }, 'team', daemon.admin.personOfNode(to)!);
  const holder = (await client.call('task.get', { task: TASK })).to;
  const places = await client.call('task.places', { task: TASK });
  assert.equal(places.can_move, true);
  assert.equal(places.places.find((place) => place.node === 'n-gone')?.shared, false);
  assert.ok(places.shared);
  daemon.tasks.place(TASK, 'm-fake');
  await assert.rejects(
    client.call('task.move', { task: TASK, from: 'm-fake', to: 'shared', request_id: 'online' }),
    (error: RpcError) => error.message === "Change device can move another person's task only when its device is offline.",
  );
  daemon.tasks.place(TASK, 'n-gone');
  await client.call('task.move', { task: TASK, from: 'n-gone', to: 'shared', request_id: 'r1' });
  await until(() => daemon.tasks.deviceMoves.last(TASK)?.state !== 'running');
  const moved = await client.call('task.get', { task: TASK });
  assert.equal(moved.last_action?.state, 'done');
  assert.equal(moved.device, places.shared);
  assert.notEqual(moved.acting, holder);
  assert.equal(daemon.sessions.get(moved.acting!)?.fx.view?.owner, 'p2');
  assert.equal(daemon.sessions.get(moved.acting!)?.fx.task?.id, TASK);
  assert.equal(daemon.sessions.get(holder)?.fx.task, null);
  assert.equal(moved.runs_on?.person, 'p2');
  assert.match(moved.last_action?.said ?? '', / Uncommitted edits stay on (.+)\. Its commits stay on \1\.$/);
  client.close();
});

/** A second task queued behind TASK, and a machine shared with the team where p1 is logged in for it. */
async function queued() {
  const move = await started();
  const { client, daemon } = move;
  const holder = (await client.call('task.get', { task: TASK })).to;
  const { task: waiting } = (await client.call('task.new', { owner: holder, title: 'Next', request_id: 'n1' })) as { task: number };
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.row.online !== false)!.node;
  daemon.admin.shares.set({ key: 'share', node: to }, 'team', daemon.admin.personOfNode(to)!);
  const account = daemon.accounts.list().accounts.find((a) => a.vendor === 'claude' && (a.person?.key ?? 'p1') === 'p1')!;
  // No account is of this tool until logIn.
  const settings = daemon.sessions.get(holder)!.settings;
  settings.vendor = 'none';
  const logIn = () => (settings.vendor = account.vendor);
  const reason = async () => (await client.call('task.places', { task: waiting })).places.find((p) => p.node === to)?.unavailable_reason;
  return { ...move, holder, waiting, to, logIn, reason };
}

test('a waiting task is sent to a new helper on a picked machine, and the agent keeps its own task', async () => {
  const { client, daemon, move, holder, waiting, to, logIn, reason } = await queued();
  const send = (from: string, request_id: string) => client.call('task.move', { task: waiting, from, to, request_id });
  const before = await client.call('task.places', { task: waiting });
  assert.equal(before.can_move, true);
  assert.equal(before.wait_reason, 'Waiting for its agent or a helper');
  assert.equal((await client.call('task.places', { task: TASK })).wait_reason, null);
  assert.equal(await reason(), 'Not logged in');
  await assert.rejects(send('', 'w0'), /Not logged in/);
  logIn();
  assert.equal(await reason(), null);
  await assert.rejects(send('n-old', 'w1'), /moved already/);
  daemon.tasks.find(waiting).hold_reason = 'the old machine is offline';
  await send('', 'w2');
  await until(() => daemon.tasks.deviceMoves.last(waiting)?.state !== 'running');
  assert.equal(daemon.tasks.find(waiting).hold_reason, null);
  const sent = await client.call('task.get', { task: waiting });
  assert.equal(sent.device, to);
  assert.equal(sent.state, 'doing');
  assert.equal(daemon.sessions.get(sent.acting!)?.fx.view?.hired_from, holder);
  assert.equal(daemon.sessions.get(holder)?.fx.task?.id, TASK);
  await move('m-fake', 'w3');
  await assert.rejects(move('m-fake', 'w4'), /already on that machine/);
  client.close();
});

test("only the person an agent works for sends its waiting task, and a person's own seat of it takes one at a time", async () => {
  const { client, daemon, net, holder, waiting, to } = await queued();
  const other = second(daemon, net, { role: 'member', person: 'p2' });
  await other.start();
  assert.equal((await other.call('task.places', { task: waiting })).can_move, false);
  await assert.rejects(
    other.call('task.move', { task: waiting, from: '', to, request_id: 'o1' }),
    (e: RpcError) => e.gate === 'role' && /still waiting/.test(e.message),
  );
  const seat = daemon.sessions.get(holder)!;
  seat.fx = { ...seat.fx, view: { ...seat.fx.view, hired_from: 'another', owner: 'p2' } };
  const places = await other.call('task.places', { task: waiting });
  assert.equal(places.can_move, false);
  assert.match(places.wait_reason!, /one task at a time/);
  client.close();
  other.close();
});

test("a helper's task that has not started is sent like a waiting one and stays with the helper", async () => {
  const { client, daemon, holder, to, logIn } = await queued();
  logIn();
  const helper = daemon.sessions.get(holder)!;
  helper.fx = { ...helper.fx, view: { ...helper.fx.view, hired_from: holder as AgentRef } };
  helper.hasTerminal = false;
  Object.assign(daemon.tasks.find(TASK), { state: 'queued', blockers: [] });
  await client.call('task.move', { task: TASK, from: 'm-fake', to, request_id: 'h1' });
  await until(() => daemon.tasks.deviceMoves.last(TASK)?.state !== 'running');
  const sent = await client.call('task.get', { task: TASK });
  assert.equal(sent.device, to);
  assert.equal(sent.acting ?? sent.to, holder);
  client.close();
});

test('an unstarted standing agent task without a device can be sent', async () => {
  const { client, daemon, holder, waiting, to, logIn } = await queued();
  logIn();
  const session = daemon.sessions.get(holder)!;
  session.hasTerminal = false;
  session.open = false;
  Object.assign(daemon.tasks.find(TASK), { state: 'queued', device: undefined, blockers: [] });
  for (const reason of ['devices_busy', 'devices_standby', 'devices_closed'] as const) {
    session.fx = {
      ...session.fx,
      view: { ...session.fx.view, status: { state: 'waiting', reason, text: 'Waiting', since: null, until: null, tasks: [] } },
    };
    const agents = await client.call('agents.list', { status: true });
    assert.deepEqual(agents.agents.find((agent) => agent.key === holder)?.status?.tasks, [TASK]);
  }
  daemon.tasks.find(waiting).created = '2000-01-01T00:00:00Z';
  session.fx.view!.status!.tasks = [waiting];
  assert.deepEqual((await client.call('agents.list', { status: true })).agents.find((agent) => agent.key === holder)?.status?.tasks, [
    waiting,
    TASK,
  ]);
  const places = await client.call('task.places', { task: TASK });
  assert.equal(places.can_move, true);
  assert.equal(places.wait_reason, 'Waiting');
  await client.call('task.move', { task: TASK, from: '', to, request_id: 'standing' });
  await until(() => daemon.tasks.deviceMoves.last(TASK)?.state !== 'running');
  const sent = await client.call('task.get', { task: TASK });
  assert.equal(sent.device, to);
  assert.equal(sent.acting ?? sent.to, holder);
  assert.deepEqual((await client.call('agents.list', { status: true })).agents.find((agent) => agent.key === holder)?.status?.tasks, [
    waiting,
  ]);
  client.close();
});

test('a running task with no kept device is where its session runs, and moves from there', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'devices');
  daemon.tasks.deviceMoves.stepMs = 1;
  await client.start();
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.row.online !== false)!.node;
  daemon.admin.shares.set({ key: 'share', node: to }, 'team', daemon.admin.personOfNode(to)!);
  const get = () => client.call('task.get', { task: TASK });
  const holder = (await get()).to;
  const session = daemon.sessions.get(holder)!;
  assert.equal(session.fx.task?.id, TASK);
  assert.equal(daemon.tasks.find(TASK).device, undefined);
  assert.equal((await get()).device, 'm-fake');
  assert.deepEqual((await get()).runs_on, { person: 'p1', device: 'm-fake' });
  assert.equal(daemon.tasks.find(TASK).device, undefined); // reading keeps nothing, so placement stays free
  const places = await client.call('task.places', { task: TASK });
  assert.equal(places.can_move, true);
  assert.ok(places.places.some((p) => p.node === 'm-fake'));
  session.open = false;
  assert.equal((await get()).device, null);
  assert.equal((await client.call('task.places', { task: TASK })).can_move, false);
  session.open = true;
  session.node = to;
  await assert.rejects(client.call('task.move', { task: TASK, from: 'm-fake', to, request_id: 's1' }), /moved already/);
  session.node = 'm-fake';
  await client.call('task.move', { task: TASK, from: 'm-fake', to, request_id: 's2' });
  session.open = false; // closed under the move, as the daemon's drain closes it
  await until(() => daemon.tasks.deviceMoves.last(TASK)?.state !== 'running');
  assert.equal(daemon.tasks.deviceMoves.last(TASK)?.state, 'done');
  assert.equal(daemon.tasks.find(TASK).device, to);
  client.close();
});

test('a machine that can get no copy of the workspace is not a place to move to', async () => {
  const { client, daemon, move } = await started();
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.row.online !== false)!.node;
  daemon.admin.shares.set({ key: 'share', node: to }, 'team', daemon.admin.personOfNode(to)!);
  daemon.spaces.moves.copied.clear(); // no other machine holds it, and one of its folders has no remote
  const places = await client.call('task.places', { task: TASK });
  assert.equal(places.places.find((p) => p.node === to)!.unavailable_reason, 'No copy of the workspace');
  assert.equal(places.places.find((p) => p.node === 'm-fake')!.unavailable_reason, null);
  assert.notEqual(places.shared, to);
  await assert.rejects(move(to, 'r1'), (e: RpcError) => e.gate === 'device' && /has no remote to copy$/.test(e.message));
  client.close();
});

test('a picked device stays until Automatic takes it back', async () => {
  const { client, daemon, holder } = await queued();
  daemon.tasks.deviceMoves.stepMs = 1;
  const places = () => client.call('agent.places', { agent: holder });
  const before = await places();
  const to = before.places.find((p) => p.node !== before.current && !p.unavailable_reason)!.node;
  await client.call('agent.device.move', { agent: holder, from: before.current!, to, request_id: 'a1' });
  await until(() => daemon.tasks.deviceMoves.agentLast(holder, TASK)?.state !== 'running');
  const picked = await places();
  assert.deepEqual([picked.current, picked.picked, picked.chosen], [to, to, true]);
  await client.call('agent.device.move', { agent: holder, from: to, to: 'automatic', request_id: 'a2' });
  const after = await places();
  assert.deepEqual([after.current, after.picked, after.chosen], [to, null, false]);
  client.close();
});

test('an agent holding a task moves it as one task_move, and a resent request returns the same action', async () => {
  const { client, daemon, holder } = await queued();
  daemon.tasks.deviceMoves.stepMs = 1;
  const before = await client.call('agent.places', { agent: holder });
  const to = before.places.find((p) => p.node !== before.current && !p.unavailable_reason)!.node;
  const call = { agent: holder, from: before.current!, to, request_id: 'a3' };
  const first = await client.call('agent.device.move', call);
  assert.equal(daemon.tasks.deviceMoves.last(TASK)?.id, first.action.id);
  assert.equal(first.action.kind, 'task_move');
  await until(() => daemon.tasks.deviceMoves.last(TASK)?.state !== 'running');
  const again = await client.call('agent.device.move', call);
  assert.equal(again.action.id, first.action.id);
  assert.equal(daemon.tasks.deviceMoves.agentLast(holder, TASK)?.id, first.action.id);
  assert.equal((await client.call('agent.places', { agent: holder })).picked, to);
  client.close();
});

for (const [name, there] of [
  ['no session', { open: false }],
  ['a session open with no worktree', { open: true, worktree: '' }],
] as const)
  test(`Automatic off an offline device moves nothing with ${name}`, async () => {
    const { client, daemon, holder } = await queued();
    const agent = daemon.sessions.get(holder)!;
    Object.assign(agent.fx, { task: null }, 'worktree' in there && { worktree: there.worktree });
    Object.assign(agent, { open: there.open, node: 'n-old' });
    const lost = await client.call('agent.places', { agent: holder });
    assert.deepEqual([lost.current, lost.edits_may_stay], ['n-old', false]);
    const { action } = await client.call('agent.device.move', { agent: holder, from: 'n-old', to: 'automatic', request_id: 'l1' });
    assert.equal(action.state, 'done');
    const after = await client.call('agent.places', { agent: holder });
    assert.deepEqual([after.picked, after.chosen, after.current !== 'n-old'], [null, false, true]);
    client.close();
  });

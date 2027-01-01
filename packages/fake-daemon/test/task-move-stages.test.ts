import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import type { AgentRef } from '@handline/contract';
import { applySeeds } from '#src/seeds.ts';
import { setup, until } from '#src/helpers.ts';
import { OWNER } from '#src/names.ts';

const TASK = 1684;

/** TASK on m-fake with a turn running, and a shared machine to move it to. */
async function working() {
  const { client, daemon } = setup();
  applySeeds(daemon, 'devices');
  daemon.tasks.place(TASK, 'm-fake');
  const moves = daemon.tasks.deviceMoves;
  moves.stepMs = 1;
  await client.start();
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.row.online !== false)!.node;
  daemon.admin.shares.set({ key: 'share', node: to }, 'team', daemon.admin.personOfNode(to)!);
  const get = () => client.call('task.get', { task: TASK });
  const session = daemon.sessions.get((await get()).to)!;
  session.state = 'running';
  const stages: string[] = [];
  client.onEvent((e) => e.type === 'task.changed' && stages.push((e.data as { last_action?: { stage: string } }).last_action?.stage ?? ''));
  await client.subscribe(['tasks']);
  const move = (request_id: string, more: { now?: boolean } = {}) =>
    client.call('task.move', { task: TASK, from: 'm-fake', to, request_id, ...more });
  const ended = async () => {
    await until(() => stages.includes(moves.last(TASK)!.state === 'cancelled' ? 'wait' : 'done'));
    return [...new Set(stages)];
  };
  return { client, daemon, moves, session, to, get, move, ended };
}

test('a move waits for the turn to end, then copies and starts', async () => {
  const { client, moves, session, move, ended } = await working();
  const { action } = await move('r1');
  assert.deepEqual([action.stage, action.cancellable], ['wait', true]);
  await new Promise((done) => setTimeout(done, 20));
  assert.equal(moves.last(TASK)!.stage, 'wait'); // as long as the turn runs
  await assert.rejects(move('r2'), /moving already/);
  await assert.rejects(client.call('task.move', { task: TASK, from: 'm-fake', to: 'automatic', request_id: 'r3' }), /moving already/);
  session.state = 'idle';
  assert.deepEqual(await ended(), ['wait', 'copying', 'starting', 'done']);
  client.close();
});

test('a move held at wait stays there when the turn ends', async () => {
  const { client, moves, session, move } = await working();
  moves.holdAt = 'wait';
  await move('r1');
  session.state = 'idle';
  await new Promise((done) => setTimeout(done, 20));
  assert.equal(moves.last(TASK)!.stage, 'wait');
  client.close();
});

test('a move told now stops the turn and takes its handoff; it can no longer be cancelled', async () => {
  const { client, session, move, ended } = await working();
  const { action } = await move('r1', { now: true });
  assert.deepEqual([action.stage, action.cancellable], ['stopping', false]);
  await assert.rejects(client.call('task.move_cancel', { task: TASK, request_id: 'c1' }), (e: RpcError) => e.gate === 'state');
  assert.deepEqual(await ended(), ['stopping', 'handoff', 'copying', 'starting', 'done']);
  assert.equal(session.state, 'idle');
  client.close();
});

test('Move now turns a waiting move into one that stops the turn, once', async () => {
  const { client, moves, move, ended } = await working();
  moves.stepMs = 30;
  const first = await move('r1');
  await client.call('task.move_now', { task: TASK, request_id: 'n1' });
  await client.call('task.move_now', { task: TASK, request_id: 'n1' }); // a resend repeats nothing
  await assert.rejects(client.call('task.move_now', { task: TASK, request_id: 'n2' }), (e: RpcError) => e.gate === 'state');
  assert.deepEqual(await ended(), ['wait', 'stopping', 'handoff', 'copying', 'starting', 'done']);
  assert.equal(moves.last(TASK)!.id, first.action.id);
  client.close();
});

test('Cancel drops a waiting move and the task stays; action.cancel does the same', async () => {
  for (const by of ['task', 'action']) {
    const { client, moves, get, move } = await working();
    moves.stepMs = 30;
    const { action } = await move('r1');
    if (by === 'task') await client.call('task.move_cancel', { task: TASK, request_id: 'c1' });
    else await client.call('action.cancel', { id: action.id, request_id: 'c1' });
    await new Promise((done) => setTimeout(done, 90));
    const kept = await get();
    assert.deepEqual([kept.last_action?.state, kept.last_action?.stage, kept.device], ['cancelled', 'wait', 'm-fake']);
    assert.equal(kept.last_action?.said, 'The move was cancelled.');
    assert.equal(kept.last_action?.cancellable, false);
    await assert.rejects(client.call('task.move_now', { task: TASK, request_id: 'n1' }), /no (device )?move under way/);
    client.close();
  }
});

test('the task is on the new machine while its session starts, and the move still runs', async () => {
  const { client, moves, to, get, move } = await working();
  moves.holdAt = 'starting';
  await move('r1', { now: true });
  await until(() => moves.last(TASK)?.stage === 'starting');
  const t = await get();
  assert.deepEqual([t.device, t.last_action?.state], [to, 'running']);
  client.close();
});

test('the runs-on seed holds a move at each stage; only the waiting one is cancelled or moved now', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'runs-on');
  await client.start();
  const stage = (task: number) => daemon.tasks.deviceMoves.last(task)!.stage;
  assert.deepEqual([9626, 9634, 9635, 9627, 9636].map(stage), ['wait', 'stopping', 'handoff', 'copying', 'starting']);
  await assert.rejects(client.call('task.move_cancel', { task: 9634, request_id: 'c1' }), (e: RpcError) => e.gate === 'state');
  await client.call('task.move_now', { task: 9626, request_id: 'n1' });
  assert.equal(stage(9626), 'stopping');
  client.close();
});

test('the chat moves a held task or its own agent with the same Move now and Cancel', async () => {
  for (const held of [true, false]) {
    const { client, daemon, moves, session, to, get } = await working();
    const agent = (await get()).to;
    if (!held) session.fx = { ...session.fx, task: null };
    moves.stepMs = 30;
    const last = async () => (await client.call('agent.places', { agent })).last_action!;
    const from = (await client.call('agent.places', { agent })).current!;
    const pick = (request_id: string) => client.call('agent.device.move', { agent, from, to, request_id });

    const { action } = await pick('r1');
    assert.deepEqual([action.kind, action.stage, action.cancellable], [held ? 'task_move' : 'agent_device_move', 'wait', true]);
    await client.call('agent.device.move_cancel', { agent, request_id: 'c1' });
    assert.deepEqual([(await last()).state, (await last()).stage], ['cancelled', 'wait']);
    await assert.rejects(client.call('agent.device.move_now', { agent, request_id: 'n0' }), /no (device )?move under way/);

    await pick('r2');
    await client.call('agent.device.move_now', { agent, request_id: 'n1' });
    await assert.rejects(client.call('agent.device.move_cancel', { agent, request_id: 'c2' }), (e: RpcError) => e.gate === 'state');
    await until(() => moves.agentLast(agent, held ? TASK : undefined)?.state === 'done');
    assert.deepEqual([session.state, session.node, (await client.call('agent.places', { agent })).picked], ['idle', to, to]);
    assert.equal(daemon.tasks.deviceMoves.agentLast(agent, held ? TASK : undefined)?.stage, 'done');
    client.close();
  }
});

test('a chat move told now from the press walks every stage, and action.cancel drops a waiting one', async () => {
  const { client, moves, session, to, get } = await working();
  const agent = (await get()).to;
  session.fx = { ...session.fx, task: null };
  const from = (await client.call('agent.places', { agent })).current!;
  const first = await client.call('agent.device.move', { agent, from, to, request_id: 'r1' });
  await client.call('action.cancel', { id: first.action.id, request_id: 'c1' });
  assert.equal(moves.agentLast(agent)?.state, 'cancelled');
  moves.holdAt = 'handoff';
  await client.call('agent.device.move', { agent, from, to, request_id: 'r2', now: true });
  await until(() => moves.agentLast(agent)?.stage === 'handoff');
  assert.equal(session.state, 'idle');
  client.close();
});

test('a chat move fails when its device goes while the turn runs, and only its person cancels it', async () => {
  const { client, daemon, moves, session, to, get } = await working();
  const agent = (await get()).to;
  session.fx = { ...session.fx, task: null };
  const from = (await client.call('agent.places', { agent })).current!;
  const { action } = await client.call('agent.device.move', { agent, from, to, request_id: 'r1' });
  const other = { role: 'member' as const, caller: 'p9', ok: () => ({}) };
  assert.throws(() => moves.findAction(action.id, other)!.cancel(), /Only the person/);
  [...daemon.admin.lent.values()].find((n) => n.node === to)!.row.online = false;
  session.state = 'idle';
  await until(() => moves.agentLast(agent)?.state === 'failed');
  assert.notEqual(session.node, to);
  client.close();
});

test('an agent has one device move at a time, whether its own or its task’s', async () => {
  for (const first of ['agent', 'task']) {
    const { client, session, to, get, move } = await working();
    const agent = (await get()).to;
    const held = session.fx.task;
    if (first === 'agent') session.fx = { ...session.fx, task: null };
    const from = (await client.call('agent.places', { agent })).current!;
    const pick = (request_id: string) => client.call('agent.device.move', { agent, from, to, request_id });
    const crossed = (e: RpcError) => e.gate === 'state' && /The agent is moving already\./.test(e.message);
    if (first === 'agent') {
      await pick('r1');
      session.fx = { ...session.fx, task: held };
      await assert.rejects(move('r2'), crossed);
      await assert.rejects(pick('r3'), crossed);
    } else {
      await move('r1');
      session.fx = { ...session.fx, task: null };
      await assert.rejects(pick('r2'), crossed);
    }
    await client.call('agent.device.move_cancel', { agent, request_id: 'c1' });
    client.close();
  }
});

test('a send of a queued task is its agent’s one move too', async () => {
  const { client, daemon, session, to, get } = await working();
  const agent = (await get()).to;
  const { task } = (await client.call('task.new', { owner: agent, title: 'later', body: 'later', request_id: 'n1' })) as { task: number };
  daemon.tasks.place(task, 'm-fake');
  daemon.tasks.deviceMoves.holdAt = 'wait';
  await client.call('task.move', { task, from: 'm-fake', to, request_id: 'q1' });
  session.state = 'idle';
  const from = (await client.call('agent.places', { agent })).current!;
  await assert.rejects(client.call('agent.device.move', { agent, from, to, request_id: 'r1' }), /agent is moving already/);
  await assert.rejects(client.call('task.move', { task: TASK, from: 'm-fake', to, request_id: 'r2' }), /agent is moving already/);
  client.close();
});

test('Move now and Cancel are for the person who began the move, or an owner, for a task and an agent', async () => {
  for (const form of ['task', 'agent']) {
    const { client, moves, session, to, get, move } = await working();
    const agent = (await get()).to;
    if (form === 'agent') session.fx = { ...session.fx, task: null };
    const from = (await client.call('agent.places', { agent })).current!;
    if (form === 'task') await move('r1');
    else await client.call('agent.device.move', { agent, from, to, request_id: 'r1' });
    const stranger = { key: 'p9', owner: false };
    const anOwner = { key: 'p9', owner: true };
    const now = (who: typeof stranger) => (form === 'task' ? moves.moveNow(TASK, who) : moves.moveNowAgent(agent, who));
    assert.throws(() => now(stranger), /Only the person who began the move, or an owner/);
    now(anOwner);
    assert.throws(() => now(anOwner), /past waiting for the turn/);
    assert.throws(() => now(stranger), /Only the person who began the move/); // the role is checked before the stage
    client.close();
  }
});

test('action.cancel of an earlier move is settled and leaves the later one running', async () => {
  const { client, moves, move } = await working();
  const first = await move('r1');
  await client.call('task.move_cancel', { task: TASK, request_id: 'c1' });
  await move('r2');
  await assert.rejects(client.call('action.cancel', { id: first.action.id, request_id: 'a1' }), /cancelled/i);
  assert.deepEqual([moves.last(TASK)?.state, moves.last(TASK)?.stage], ['running', 'wait']);
  client.close();
});

test('a takeover does not give a seat that is moving a second move', async () => {
  const { client, daemon, moves, session, to, get } = await working();
  const agent = (await get()).to;
  session.fx = { ...session.fx, view: { ...session.fx.view, owner: 'p9' } };
  const view = { ...session.fx.view, hired_from: agent as AgentRef, owner: OWNER };
  daemon.sessions.set('a99', { ...session, fx: { ...session.fx, name: 'a99', task: null, view } });
  moves.beginAgent('a99', 'm-fake', OWNER);
  daemon.tasks.place(TASK, 'n-gone'); // a takeover is of an offline device's task
  await client.call('task.move', { task: TASK, from: 'n-gone', to, request_id: 'r1' });
  session.state = 'idle';
  await until(() => moves.last(TASK)?.state === 'failed');
  assert.equal(moves.last(TASK)?.said, 'The agent is moving already.');
  client.close();
});

test('a chat move follows the task its turn changes; the task page’s move fails', async () => {
  for (const from of ['chat held', 'chat free', 'page']) {
    const { client, daemon, moves, session, to, get, move } = await working();
    const agent = (await get()).to;
    const held = session.fx.task!;
    const { task } = (await client.call('task.new', { owner: agent, title: 'next', body: 'next', request_id: 'n1' })) as { task: number };
    daemon.tasks.place(task, 'm-fake');
    if (from === 'chat free') session.fx = { ...session.fx, task: null };
    const source = (await client.call('agent.places', { agent })).current!;
    if (from === 'page') await move('r1');
    else await client.call('agent.device.move', { agent, from: source, to, request_id: 'r1' });
    session.fx = { ...session.fx, task: { ...held, id: task } };
    session.state = 'idle';
    await until(() => (moves.agentLast(agent)?.state ?? moves.last(TASK)?.state) !== 'running' && moves.taskMoving(agent) === undefined);
    if (from === 'page') assert.equal(moves.last(TASK)?.state, 'failed');
    else assert.deepEqual([session.node, daemon.tasks.find(task).device, moves.picks.get(agent)], [to, to, to]);
    client.close();
  }
});

test('a chat move planned again refuses a task that runs for someone else', async () => {
  const { client, daemon, moves, session, to, get } = await working();
  const agent = (await get()).to;
  const held = session.fx.task!;
  const { task } = (await client.call('task.new', { owner: agent, title: 'theirs', body: 'theirs', request_id: 'n1' })) as { task: number };
  daemon.tasks.place(task, 'm-fake');
  daemon.tasks.find(task).run_as = 'p2';
  const from = (await client.call('agent.places', { agent })).current!;
  await client.call('agent.device.move', { agent, from, to, request_id: 'r1' });
  session.fx = { ...session.fx, task: { ...held, id: task } };
  session.state = 'idle';
  await until(() => moves.last(TASK)?.state === 'failed');
  assert.deepEqual([daemon.tasks.find(task).device, daemon.tasks.find(task).run_as], ['m-fake', 'p2']);
  client.close();
});

test('a chat move planned again refuses a device that can get no copy of the workspace', async () => {
  const { client, daemon, moves, session, to, get } = await working();
  const agent = (await get()).to;
  const held = session.fx.task!;
  const { task } = (await client.call('task.new', { owner: agent, title: 'next', body: 'next', request_id: 'n1' })) as { task: number };
  daemon.tasks.place(task, 'm-fake');
  const from = (await client.call('agent.places', { agent })).current!;
  await client.call('agent.device.move', { agent, from, to, request_id: 'r1' });
  daemon.spaces.moves.copied.clear();
  daemon.admin.worktrees.repos.length = 0;
  session.fx = { ...session.fx, task: { ...held, id: task } };
  session.state = 'idle';
  await until(() => moves.last(TASK)?.state === 'failed');
  assert.match(moves.last(TASK)!.said, /has no remote to copy/);
  assert.equal(daemon.tasks.find(task).device, 'm-fake');
  client.close();
});

test('a chat move by an agent with no task refuses a device that can get no copy of the workspace, at the press and after its turn', async () => {
  const { client, daemon, moves, session, to, get } = await working();
  const agent = (await get()).to;
  session.fx = { ...session.fx, task: null };
  const from = (await client.call('agent.places', { agent })).current!;
  const pick = (request_id: string) => client.call('agent.device.move', { agent, from, to, request_id });
  await pick('r1');
  daemon.spaces.moves.copied.clear();
  daemon.admin.worktrees.repos.length = 0;
  session.state = 'idle';
  await until(() => moves.agentLast(agent)?.state === 'failed');
  assert.match(moves.agentLast(agent)!.said, /has no remote to copy/);
  await assert.rejects(pick('r2'), /has no remote to copy/);
  client.close();
});

test('a chat pick by an agent with no task is refused at the press when the device has no login for it', async () => {
  const { client, moves, session, to, get } = await working();
  const agent = (await get()).to;
  session.fx = { ...session.fx, task: null };
  session.settings.vendor = 'none'; // no account is of this tool
  const from = (await client.call('agent.places', { agent })).current!;
  await assert.rejects(client.call('agent.device.move', { agent, from, to, request_id: 'r1' }), /Not logged in/);
  assert.equal(moves.agentLast(agent), undefined);
  client.close();
});

test('a chat move of a task not started yet is not planned again when the task is discarded', async () => {
  const { client, daemon, moves, session, to, get } = await working();
  const agent = (await get()).to;
  // Queued, on a helper with no terminal: the send waits instead of moving a session.
  Object.assign(daemon.tasks.find(TASK), { state: 'queued', blockers: [] });
  session.hasTerminal = false;
  session.fx = { ...session.fx, view: { ...session.fx.view, hired_from: agent as AgentRef } };
  moves.stepMs = 30;
  const from = (await client.call('agent.places', { agent })).current!;
  await client.call('agent.device.move', { agent, from, to, request_id: 'r1' });
  Object.assign(daemon.tasks.find(TASK), { state: 'discarded' });
  await until(() => moves.last(TASK)?.state !== 'running');
  assert.equal(moves.last(TASK)?.state, 'failed');
  client.close();
});

test('Automatic off an offline device is refused when no device can start the agent', async () => {
  const { client, daemon, session, get } = await working();
  const agent = (await get()).to;
  Object.assign(session, { node: 'n-gone', open: true });
  session.fx = { ...session.fx, task: null, worktree: '/work' };
  daemon.spaces.moves.copied.clear();
  daemon.admin.worktrees.repos.length = 0;
  const pick = client.call('agent.device.move', { agent, from: 'n-gone', to: 'automatic', request_id: 'r1' });
  await assert.rejects(pick, /No device can take it now/);
  client.close();
});

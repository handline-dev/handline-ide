import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { second, setup, until } from '#src/helpers.ts';

const TASK = 1684;

async function started(from = 'm-fake') {
  const { client, daemon } = setup();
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
  return { client, daemon, get, move, ended };
}

test('task places lists available machines and reflects a move in progress', async () => {
  const { client, daemon, move } = await started();
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.on && n.row.online !== false)!.node;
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
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.on && n.row.online !== false)!.node;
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
  assert.match(done.comments.at(-1)!.text, /^Moved from mac to .* Uncommitted edits stay on mac\.$/);
  await until(() => stages.includes('done'));
  assert.deepEqual([...new Set(stages)], ['wait', 'draining', 'reading', 'done']);
  await client.call('action.dismiss', { action: first.action.id, request_id: 'd1' });
  assert.equal((await get()).last_action, undefined);
  client.close();
});

test('a failed move keeps the machine and says why; a new request tries again', async () => {
  const { client, daemon, move, ended } = await started();
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.on && n.row.online !== false)!.node;
  daemon.admin.shares.set({ key: 'share', node: to }, 'team', daemon.admin.personOfNode(to)!);
  daemon.tasks.deviceMoves.failNext = 'the agent is still working; move it again when it finishes';
  const { action } = await move(to, 'r1');
  const failed = await ended();
  assert.equal(failed.last_action?.said, 'the agent is still working; move it again when it finishes');
  assert.equal(failed.device, 'm-fake');
  await assert.rejects(client.call('action.cancel', { id: action.id, request_id: 'c1' }), /Already failed/);
  await move(to, 'r2');
  assert.equal((await ended()).device, to);
  client.close();
});

test('a move is refused for a stale source, the same machine and a machine that is not shared', async () => {
  const { client, daemon, move } = await started();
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
  const to = [...daemon.admin.lent.values()].find((n) => n.node !== 'm-fake' && n.on && n.row.online !== false)!.node;
  daemon.admin.shares.set({ key: 'share', node: to }, 'team', daemon.admin.personOfNode(to)!);
  const holder = (await client.call('task.get', { task: TASK })).to;
  const places = await client.call('task.places', { task: TASK });
  assert.equal(places.can_move, true);
  assert.equal(places.places.find((place) => place.node === 'n-gone')?.shared, false);
  assert.ok(places.shared);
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
  client.close();
});

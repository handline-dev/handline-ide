import assert from 'node:assert/strict';
import { test } from 'node:test';
import { setup, until } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

test('a queued task says its typed cause in task.get and task.places', async (t) => {
  const { daemon, client } = setup();
  t.after(() => client.close());
  applySeeds(daemon, ['runs-on']);
  await client.start();
  const causes = [
    [9631, { kind: 'behind_task', task: 9621 }],
    [9632, { kind: 'cpu_limit', device: 'n-d-mini' }],
    [9633, { kind: 'accounts_over_pace' }],
  ] as const;
  for (const [task, expected] of causes) {
    const { waiting } = await client.call('task.get', { task });
    const places = await client.call('task.places', { task });
    assert.deepEqual(waiting?.cause, expected);
    assert.deepEqual([places.wait_cause, places.wait_reason], [expected, waiting?.text]);
  }
});

test('a begun task reads as doing, and says its cause in task.places only', async (t) => {
  const { daemon, client } = setup();
  t.after(() => client.close());
  applySeeds(daemon, ['runs-on']);
  await client.start();
  const causes = [
    [9622, { kind: 'device_offline', device: 'n-d-air' }, 'since'],
    [9629, { kind: 'device_offline', device: 'n-d-air' }, 'since'],
    [9630, { kind: 'usage_wall', account: 'alpha' }, 'until'],
  ] as const;
  for (const [task, expected, time] of causes) {
    const got = await client.call('task.get', { task });
    assert.deepEqual([got.state, got.waiting, got.hold_reason], ['doing', null, null]);
    const places = await client.call('task.places', { task });
    const { [time]: at, ...cause } = places.wait_cause as Record<string, unknown>;
    assert.ok(at);
    assert.deepEqual([cause, places.wait_reason], [expected, null]);
  }
  assert.equal((await client.call('task.places', { task: 9621 })).wait_cause, undefined);
  daemon.tasks.find(9622).blockers = [{ task: 9621, reason: '' }];
  assert.equal((await client.call('task.places', { task: 9622 })).wait_cause, undefined);
});

test('a hold ends with what it was about, and never outranks a blocker', async (t) => {
  const { daemon, client } = setup();
  t.after(() => client.close());
  applySeeds(daemon, ['runs-on']);
  await client.start();
  const get = (task: number) => client.call('task.get', { task });
  assert.match((await get(9632)).hold_reason!, /^waiting: .* CPU limit \(for \d+s\)$/);
  daemon.tasks.find(9632).blockers = [{ task: 9621, reason: '' }];
  assert.equal((await get(9632)).waiting?.on, 'task');
  assert.equal((await client.call('task.places', { task: 9632 })).wait_cause, undefined);
  daemon.tasks.done({ task: 9621 });
  assert.equal((await get(9631)).waiting, null);
  assert.equal((await client.call('task.places', { task: 9631 })).wait_cause, undefined);
  daemon.tasks.start(9633);
  assert.equal((await get(9633)).waiting, null);
});

test('a moved task drops the cause that was about its old device', async (t) => {
  const { daemon, client } = setup();
  t.after(() => client.close());
  applySeeds(daemon, ['runs-on']);
  daemon.tasks.deviceMoves.stepMs = 1;
  await client.start();
  await client.call('task.move', { task: 9622, from: 'n-d-air', to: 'shared', request_id: 'm1' });
  await until(() => daemon.tasks.deviceMoves.last(9622)?.state !== 'running');
  assert.equal((await client.call('task.get', { task: 9622 })).waiting, null);
  assert.equal((await client.call('task.places', { task: 9622 })).wait_cause, undefined);
});

test('a refused task.places still says what holds the task', async (t) => {
  const { daemon, client } = setup();
  t.after(() => client.close());
  applySeeds(daemon, ['runs-on']);
  await client.start();
  daemon.tasks.find(9632).run_as = 'p-someone-else';
  const places = await client.call('task.places', { task: 9632 });
  assert.deepEqual([places.can_move, places.wait_cause?.kind], [false, 'cpu_limit']);
});

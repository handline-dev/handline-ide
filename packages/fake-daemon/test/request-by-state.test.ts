import assert from 'node:assert/strict';
import { test } from 'node:test';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

test('a request says how many of its sub-tasks are done, and each finished one what it changed', async (t) => {
  const { daemon, client } = setup({});
  t.after(() => client.close());
  applySeeds(daemon, ['request-by-state']);
  await client.start();
  const row = (await client.call('requests.view', {})).in_progress.find((r) => r.task === 9600)!;
  assert.deepEqual(row.subtasks, { total: 39, done: 30 });

  const { subtasks } = await client.call('task.get', { task: 9600 });
  const live = subtasks.filter((s) => s.state !== 'discarded');
  const done = live.filter((s) => s.state === 'done');
  assert.deepEqual({ total: live.length, done: done.length }, row.subtasks);
  assert.deepEqual([...new Set(subtasks.map((s) => s.state))].sort(), ['discarded', 'doing', 'done', 'draft', 'queued']);
  assert.ok(done.every((s) => s.done));
  assert.ok(subtasks.every((s) => s.state === 'done' || (s.done === null && s.release_notes!.length === 0)));
  assert.equal(done.filter((s) => s.release_notes!.length > 0).length, 10);

  const two = done.find((s) => s.release_notes!.length === 2)!;
  assert.deepEqual((await client.call('task.get', { task: two.id })).release_notes, two.release_notes);
});

// A task's list row and its change notice carry the contract's Task only: fields the fake keeps for task.get (done lines, history,
// review) stay out, as the daemon adds them only to the detail.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

const ROW_ONLY = ['lines', 'covers', 'answers', 'turnLog', 'asked', 'handoffLog', 'segments', 'history', 'review', 'commits'];

test("after a comment on, and a read of, a story with done lines, neither its list row nor its change notice carries the fake's own fields", async () => {
  const { client, daemon } = setup({ client: 'boss' });
  applySeeds(daemon, 'story-lines-done');
  await client.start();
  const changed: Record<string, unknown>[] = [];
  client.onEvent((e) => e.type === 'task.changed' && changed.push(e.data));
  await client.subscribe(['tasks']);
  assert.equal((await client.call('task.get', { task: 9430 })).lines?.[0]?.covered_by.length, 1);
  await client.call('task.comment.add', { task: 9430, text: 'looks good', request_id: 'c1' });
  await client.call('task.seen', { task: 9430 });
  const row = (await client.call('tasks.list', { ids: [9430] })).items[0] as unknown as Record<string, unknown>;
  for (let i = 0; i < 50 && !changed.length; i++) await new Promise((r) => setTimeout(r, 10));
  assert.ok(changed.length);
  for (const data of [row, ...changed])
    assert.deepEqual(
      ROW_ONLY.filter((k) => k in data),
      [],
    );
  client.close();
});

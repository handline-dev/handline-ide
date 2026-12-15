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

test('a list row says which person a request is from: the one who opened it, or the one its row names when an agent did', async () => {
  const { client, daemon } = setup({ client: 'boss' });
  const row = { from: 'human', to: 'handline.architect', title: 't', state: 'queued' as const }; // local-ref-ok: a fixture agent name
  daemon.tasks.seed({ ...row, id: 9501, my_request: true });
  daemon.tasks.seed({ ...row, id: 9502, my_request: true, from: row.to, requested_by: 'p2' });
  daemon.tasks.seed({ ...row, id: 9503 });
  await client.start();
  const { task } = await client.call('task.new', { owner: row.to, title: 'asked here', body: 'b', request_id: 'n1' });
  const { items } = await client.call('tasks.list', { ids: [9501, 9502, 9503, task] });
  assert.deepEqual(Object.fromEntries(items.map((t) => [t.id, t.requested_by])), {
    9501: 'human',
    9502: 'p2',
    9503: null,
    [task]: 'human',
  });
  client.close();
});

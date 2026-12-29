import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('a new wait takes a Ready off the founder, and an Approve on it is refused', async () => {
  const s = setup({ client: 'boss' });
  applySeeds(s.daemon, 'story-review');
  await s.client.start();
  await s.client.call('task.edit', { task: 9411, blocked_by: 9412, request_id: 'a1' });
  const after = await s.client.call('task.get', { task: 9411 });
  assert.equal(after.review?.ready, false);
  assert.deepEqual(after.turns ?? [], []);
  await assert.rejects(s.client.call('task.ok', { task: 9411, request_id: 'a2' }), /took T9411 back: waits on T9412/);
});

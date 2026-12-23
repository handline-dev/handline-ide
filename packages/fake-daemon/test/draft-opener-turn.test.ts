import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test("the founder's comment with the opener's turn on a draft puts it on top and leaves the draft a draft", async () => {
  const s = setup({ client: 'boss' });
  applySeeds(s.daemon, 'story');
  await s.client.start();
  const before = await s.client.call('task.get', { task: 9404 });
  assert.equal(before.state, 'draft');
  const opener = before.from;
  await s.client.call('task.comment.add', { task: 9404, text: 'Match whole words only', turn: opener, request_id: 'a1' });
  const after = await s.client.call('task.get', { task: 9404 });
  assert.equal(after.state, 'draft');
  assert.deepEqual(
    after.turns?.map((t) => t.agent),
    [opener],
  );
  const listed = (await s.client.call('tasks.list', { parent: 9400, all: true })).items.find((x) => x.id === 9404);
  assert.equal(listed?.from, opener);
  assert.deepEqual(
    listed?.turns?.map((t) => t.agent),
    [opener],
  );
  // another agent's turn is still refused
  await assert.rejects(s.client.call('task.comment.add', { task: 9405, text: 'x', turn: 'handline.auditor', request_id: 'a2' })); // local-ref-ok
});

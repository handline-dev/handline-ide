import { test } from 'node:test';
import assert from 'node:assert/strict';
import { second, setup } from '#src/helpers.ts';

test('person-written task words can only be edited by their writer', async () => {
  const s = setup({ client: 'owner' });
  const other = second(s.daemon, s.net, { role: 'member', person: 'p2', name: 'Other' });
  const agent = second(s.daemon, s.net, { role: 'agent', name: 'handline.architect' }); // local-ref-ok
  await Promise.all([s.client.start(), other.start(), agent.start()]);
  s.daemon.tasks.seed({ id: 9999, from: 'human', to: 'handline.architect', title: 'Seed', state: 'queued', body: 'Seed words' }); // local-ref-ok
  await assert.rejects(agent.call('task.edit', { task: 9999, body: 'Changed', request_id: 'seed' }), /own message/);
  const { task } = await other.call('task.new', { owner: 'handline.architect', title: 'Task', body: 'Original', request_id: '1' }); // local-ref-ok
  for (const client of [s.client, agent])
    await assert.rejects(client.call('task.edit', { task, body: 'Changed', request_id: '2' }), /own message/);
  assert.equal((await s.client.call('task.get', { task })).body, 'Original');
  await other.call('task.edit', { task, body: 'Own edit', request_id: '3' });
  const { comment } = await other.call('task.comment.add', { task, text: 'Original comment', request_id: '4' });
  assert.ok(comment);
  for (const client of [s.client, agent])
    await assert.rejects(client.call('task.comment.edit', { task, comment, text: 'Changed', request_id: '5' }), /own message/);
  assert.equal(
    (await s.client.call('task.get', { task })).comments.find((item: { id: number }) => item.id === comment)?.text,
    'Original comment',
  );
  await other.call('task.comment.edit', { task, comment, text: 'Own comment', request_id: '6' });
  await s.client.call('task.comment.delete', { task, comment, request_id: '7' });
  const made = await agent.call('task.new', { owner: 'handline.architect', title: 'Agent task', body: 'Agent words', request_id: '8' }); // local-ref-ok
  await s.client.call('task.edit', { task: made.task, body: 'Edited agent words', request_id: '9' });
  const written = await agent.call('task.comment.add', { task, text: 'Agent comment', request_id: '10' });
  assert.ok(written.comment);
  await s.client.call('task.comment.edit', { task, comment: written.comment, text: 'Edited agent comment', request_id: '11' });
  s.client.close();
  other.close();
  agent.close();
});

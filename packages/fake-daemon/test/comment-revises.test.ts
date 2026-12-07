import { test } from 'node:test';
import assert from 'node:assert/strict';
import { second, setup } from '#src/helpers.ts';

const AGENT = 'handline.architect'; // local-ref-ok: the fake's seeded agents

test("a comment revises only its author's own comment on the task, and only its newest version", async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const worker = second(s.daemon, s.net, { client: AGENT });
  await worker.start();
  const task = (await s.client.call('task.new', { owner: AGENT, title: 'a task', body: 'build it', request_id: 'r1' })).task;
  const first = (await worker.call('task.comment.add', { task, text: 'v1', request_id: 'r2' })).comment;
  const founders = (await s.client.call('task.comment.add', { task, text: '> v1\nno', request_id: 'r3' })).comment;
  const revised = (await worker.call('task.comment.add', { task, text: 'v2', revises: first, request_id: 'r4' })).comment;
  await assert.rejects(worker.call('task.comment.add', { task, text: 'v3', revises: first, request_id: 'r5' }), /newest version, comment/);
  await assert.rejects(worker.call('task.comment.add', { task, text: 'x', revises: founders, request_id: 'r6' }), /of your own/);
  await assert.rejects(worker.call('task.comment.add', { task, text: 'x', revises: 999, request_id: 'r7' }), /no comment 999/);
  const t = await s.client.call('task.get', { task });
  assert.equal(t.comments.find((m: { id: number }) => m.id === revised)?.revises, first);
  worker.close();
  s.client.close();
});

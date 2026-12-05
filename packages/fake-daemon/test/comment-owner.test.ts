import { test } from 'node:test';
import assert from 'node:assert/strict';
import { second, setup } from '#src/helpers.ts';

const AGENT = 'handline.architect'; // local-ref-ok: the fake's seeded agents
const NEXT = 'handline.auditor'; // local-ref-ok

test("the founder's answer with a new assignee gives the task to it, and owner goes with no turn, done or later", async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const worker = second(s.daemon, s.net, { client: AGENT });
  await worker.start();
  const task = (await s.client.call('task.new', { owner: AGENT, title: 'a task', body: 'build it', request_id: 'o1' })).task;
  await worker.call('task.comment.add', { task, text: 'A or B?', turn: 'human', request_id: 'o2' });
  const withOwner = [{ turn: 'human' }, { turn: AGENT, done: 'it passes' }, { later: 'human' }];
  for (const [i, more] of withOwner.entries()) {
    const call = worker.call('task.comment.add', { task, text: 'x', owner: NEXT, ...more, request_id: `o3${i}` });
    await assert.rejects(call, /owner goes with no turn, done or later/);
  }
  await s.client.call('task.comment.add', { task, text: `B, @${NEXT} takes it`, owner: NEXT, request_id: 'o4' });
  const t = await s.client.call('task.get', { task });
  assert.deepEqual([t.to, t.acting, t.turns], [NEXT, NEXT, []]);
  worker.close();
  s.client.close();
});

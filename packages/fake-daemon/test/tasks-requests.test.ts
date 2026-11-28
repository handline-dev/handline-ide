import { test } from 'node:test';
import assert from 'node:assert/strict';
import { second, setup } from '#src/helpers.ts';
import { REQUEST_SEEDS } from '#src/seeds-requests.ts';

const ARCH = 'handline.architect'; // local-ref-ok: a fixture agent name

test('a read marker counts the comments above it, never moves back, and drops a read task out of requests.pending', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const agent = second(s.daemon, s.net, { role: 'agent', client: ARCH });
  await agent.start();
  const task = (await s.client.call('task.new', { owner: 'human', title: 'decide this', body: 'b', request_id: 'r1' })).task as number;
  await agent.call('task.comment.add', { task, text: 'first', request_id: 'r2' });
  await agent.call('task.comment.add', { task, text: 'second', request_id: 'r3' });
  const t = await s.client.call('task.get', { task });
  assert.deepEqual([t.unread, t.first_unread], [2, 1]);
  const before = await s.client.call('requests.pending', {});
  assert.deepEqual(
    [before.comments.map((r) => [r.task, r.kind, r.unread, r.first_unread]), before.counts.comments, before.counts.needs_you],
    [[[task, 'comment', 2, 1]], 1, 1],
  );
  await s.client.call('task.seen', { task, upto: 1, request_id: 'r4' });
  assert.deepEqual([(await s.client.call('task.get', { task })).unread, (await s.client.call('task.get', { task })).first_unread], [1, 2]);
  await s.client.call('task.seen', { task, upto: 0, request_id: 'r5' });
  assert.equal((await s.client.call('task.get', { task })).unread, 1, 'a lower number changes nothing');
  await s.client.call('task.seen', { task, request_id: 'r6' });
  assert.deepEqual(
    [(await s.client.call('task.get', { task })).unread, (await s.client.call('requests.pending', {})).counts.comments],
    [0, 0],
  );
  assert.equal((await agent.call('task.get', { task })).unread, 0, 'an agent sees none');
  agent.close();
  s.client.close();
});

test('requests.pending holds an answer-needed item until it is answered, and counts drafts', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const pending = await s.client.call('requests.pending', {});
  assert.ok(pending.answer.length > 0, 'the fixtures hold a permission ask and a decision');
  assert.ok(pending.answer.every((r) => ['allow', 'decide', 'ask'].includes(r.kind)));
  assert.equal(pending.counts.answer, pending.answer.length);
  const draft = (await s.client.call('task.new', { owner: ARCH, title: 'a draft', body: 'b', request_id: 'd1' })).task as number;
  await s.client.call('task.draft', { tasks: [draft], request_id: 'd2' });
  const counts = (await s.client.call('requests.pending', {})).counts;
  assert.equal((await s.client.call('task.get', { task: draft })).state, 'draft');
  assert.equal(counts.drafts, (await s.client.call('tasks.list', { state: 'draft' })).items.length);
  s.client.close();
});

test('tasks.list serves open and draft whole, and closed by cursor with done and discarded together', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const open = await s.client.call('tasks.list', { state: 'open', limit: 1 });
  assert.ok(open.items.length > 1 && !open.more, 'every open row, whatever the limit');
  assert.ok(open.items.every((t) => t.state === 'queued' || t.state === 'doing'));
  const a = (await s.client.call('task.new', { owner: ARCH, title: 'a', body: 'b', request_id: 'c1' })).task as number;
  const b = (await s.client.call('task.new', { owner: ARCH, title: 'b', body: 'b', request_id: 'c2' })).task as number;
  await s.client.call('task.done', { task: a, evidence: 'x', request_id: 'c3' });
  await s.client.call('task.discard', { task: b, reason: 'no', request_id: 'c4' });
  const page = await s.client.call('tasks.list', { state: 'closed', order: 'closed', limit: 1 });
  assert.ok(page.more && page.next);
  const rest = await s.client.call('tasks.list', { state: 'closed', order: 'closed', cursor: page.next, limit: 200 });
  const states = new Set([...page.items, ...rest.items].map((t) => t.state));
  assert.ok(states.has('done') && states.has('discarded'));
  await assert.rejects(s.client.call('tasks.list', { state: 'closed' }), /order/);
  s.client.close();
});

test('a finished request stays unseen until task.seen, in the list and in the count', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const task = (await s.client.call('task.new', { owner: ARCH, title: 'built', body: 'b', request_id: 'r1' })).task;
  s.daemon.requests.add({ title: 'built', task, status: 'done', ended: { outcome: 'done', at: '2026-01-01T00:00:00Z', seen: false } });
  s.daemon.requests.add({ title: 'open', task: 78 });
  const unseen = await s.client.call('requests.list', { unseen: true });
  assert.deepEqual(
    unseen.items.map((r) => r.task),
    [task],
  );
  assert.equal((await s.client.call('requests.pending', {})).counts.unseen_results, 1);
  await s.client.call('task.seen', { task, request_id: 'r2' });
  assert.equal((await s.client.call('requests.pending', {})).counts.unseen_results, 0);
  assert.deepEqual((await s.client.call('requests.list', { unseen: true })).items, []);
});

test('requests.pending puts the rows that hold work up first, the longest wait first, and lists a draft left behind as run', async () => {
  const s = setup({ client: 'boss' });
  REQUEST_SEEDS['draft-runs']!(s.daemon);
  await s.client.start();
  const pending = await s.client.call('requests.pending', {});
  const row = (task: number) => pending.answer.find((r) => r.task === task);
  assert.deepEqual(
    pending.answer.slice(0, 2).map((r) => [r.task, r.kind, r.holds]),
    [
      [3950, 'run', [3951, 3952]],
      [3954, 'decide', [3955]],
    ],
  );
  assert.deepEqual([row(3953)?.kind, row(3953)?.holds], ['run', []]);
  assert.ok(pending.answer.every((r) => Array.isArray(r.holds)));
  assert.equal(pending.counts.answer, pending.answer.length - pending.counts.notes);
  s.client.close();
});

test('a run row leaves when its draft is queued or discarded, and a left-behind one when the founder sees its task', async () => {
  const s = setup({ client: 'boss' });
  REQUEST_SEEDS['draft-runs']!(s.daemon);
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const runs = async () => (await s.client.call('requests.pending', {})).answer.filter((r) => r.kind === 'run').map((r) => r.task);
  assert.deepEqual(await runs(), [3950, 3953]);
  await s.client.call('task.seen', { task: 3950, request_id: 'r1' });
  assert.deepEqual(await runs(), [3950, 3953], 'a draft that holds work stays when seen');
  await s.client.call('task.queue', { tasks: [3950], request_id: 'r2' });
  assert.deepEqual(await runs(), [3953]);
  await s.client.call('task.seen', { task: 3953, request_id: 'r3' });
  assert.deepEqual(await runs(), []);
  s.client.close();
});

test('a run row leaves when its draft is discarded', async () => {
  const s = setup({ client: 'boss' });
  REQUEST_SEEDS['draft-runs']!(s.daemon);
  s.daemon.tasks.verbs = true;
  await s.client.start();
  await s.client.call('task.discard', { task: 3953, reason: 'no', request_id: 'r1' });
  const pending = await s.client.call('requests.pending', {});
  assert.deepEqual(
    pending.answer.filter((r) => r.kind === 'run').map((r) => r.task),
    [3950],
  );
  s.client.close();
});

test('requests.view answers the turn, the rows put off and the counts in one read, and requests.pending agrees', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const pending = await s.client.call('requests.pending', {});
  const view = await s.client.call('requests.view', {});
  assert.equal(view.counts.turn, pending.counts.answer);
  assert.deepEqual([view.later, typeof view.decided_more], [[], 'boolean']);
  const first = view.turn.find((r) => r.source && r.source !== 'proposal' && r.source !== 'prompt' && r.id);
  assert.ok(first, 'the fixtures hold a row that can be put off');
  const key = `${first.source}:${first.id}`;
  const until = new Date(Date.now() + 3_600_000).toISOString();
  await s.client.call('prefs.set', { changes: { nav: { later: { [key]: { until } } } }, request_id: 'l1' });
  const put = await s.client.call('requests.view', {});
  assert.deepEqual([put.later.map((r) => [r.id, r.later]), put.counts.turn], [[[first.id, { until }]], view.counts.turn - 1]);
  const held = await s.client.call('requests.pending', {});
  assert.deepEqual(
    [held.counts.answer, held.answer.some((r) => r.source === first.source && r.id === first.id), 'later' in held],
    [put.counts.turn, false, false],
  );
  const past = new Date(Date.now() - 1000).toISOString();
  await s.client.call('prefs.set', { changes: { nav: { later: { [key]: { until: past } } } }, request_id: 'l2' });
  const back = await s.client.call('requests.pending', {});
  assert.deepEqual([back.counts.answer, (await s.client.call('requests.view', {})).later], [pending.counts.answer, []]);
  await assert.rejects(s.client.call('requests.view', { decided_limit: 0 }));
  s.client.close();
});

test('a note is news, never put off: it stays in requests.pending while a later is set on it', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const agent = second(s.daemon, s.net, { role: 'agent', client: ARCH });
  await agent.start();
  const task = (await s.client.call('task.new', { owner: ARCH, title: 'work', body: 'b', request_id: 'n1' })).task as number;
  await agent.call('task.comment.add', { task, text: '<@human> heads up', request_id: 'n2' });
  const note = (await s.client.call('requests.pending', {})).answer.find((r) => r.kind === 'note' && r.task === task);
  assert.ok(note?.source && note.id, 'the comment is a note');
  const until = new Date(Date.now() + 3_600_000).toISOString();
  await s.client.call('prefs.set', { changes: { nav: { later: { [`${note.source}:${note.id}`]: { until } } } }, request_id: 'n3' });
  const held = await s.client.call('requests.pending', {});
  assert.deepEqual(
    [held.answer.some((r) => r.kind === 'note' && r.task === task), (await s.client.call('requests.view', {})).later],
    [true, []],
  );
  agent.close();
  s.client.close();
});

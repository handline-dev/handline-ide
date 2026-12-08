import { test } from 'node:test';
import assert from 'node:assert/strict';
import { second, setup, until } from '#src/helpers.ts';
import { REQUEST_SEEDS } from '#src/seeds-requests.ts';

const ARCH = 'handline.architect'; // local-ref-ok: a fixture agent name

test('a read marker counts the comments above it, never moves back, and drops a read task out of requests.pending', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const agent = second(s.daemon, s.net, { role: 'agent', client: ARCH });
  await agent.start();
  const task = (await s.client.call('task.new', { owner: 'human', title: 'decide this', body: 'b', request_id: 'r1' })).task;
  await agent.call('task.comment.add', { task, text: 'first', request_id: 'r2' });
  await agent.call('task.comment.add', { task, text: 'second', request_id: 'r3' });
  const t = await s.client.call('task.get', { task });
  assert.deepEqual([t.unread, t.first_unread], [2, 1]);
  const before = await s.client.call('requests.pending', {});
  assert.deepEqual(
    [before.comments.map((r) => [r.task, r.kind, r.unread, r.first_unread]), before.answer.some((r) => r.task === task)],
    [[[task, 'comment', 2, 1]], false], // a todo of the founder's own asks them nothing
  );
  await s.client.call('task.seen', { task, upto: 1, request_id: 'r4' });
  assert.deepEqual([(await s.client.call('task.get', { task })).unread, (await s.client.call('task.get', { task })).first_unread], [1, 2]);
  await s.client.call('task.seen', { task, upto: 0, request_id: 'r5' });
  assert.equal((await s.client.call('task.get', { task })).unread, 1, 'a lower number changes nothing');
  await s.client.call('task.seen', { task, request_id: 'r6' });
  assert.deepEqual(
    [(await s.client.call('task.get', { task })).unread, (await s.client.call('requests.pending', {})).comments.length],
    [0, 0],
  );
  assert.equal((await agent.call('task.get', { task })).unread, 0, 'an agent sees none');
  agent.close();
  s.client.close();
});

test('requests.pending holds an answer-needed item until it is answered', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const pending = await s.client.call('requests.pending', {});
  assert.ok(pending.answer.length > 0, 'the fixtures hold a permission ask and a decision');
  assert.ok(pending.answer.every((r) => ['allow', 'decide', 'ask'].includes(r.kind)));
  s.client.close();
});

test('tasks.list serves open and draft whole, and closed by cursor with done and discarded together', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const open = await s.client.call('tasks.list', { state: 'open', limit: 1 });
  assert.ok(open.items.length > 1 && !open.more, 'every open row, whatever the limit');
  assert.ok(open.items.every((t) => t.state === 'queued' || t.state === 'doing'));
  const a = (await s.client.call('task.new', { owner: ARCH, title: 'a', body: 'b', request_id: 'c1' })).task;
  const b = (await s.client.call('task.new', { owner: ARCH, title: 'b', body: 'b', request_id: 'c2' })).task;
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

test('requests.pending puts the rows that hold work up first and lists no draft, not even one queued work waits on', async () => {
  const s = setup({ client: 'boss' });
  REQUEST_SEEDS['held-turn'](s.daemon);
  await s.client.start();
  const pending = await s.client.call('requests.pending', {});
  assert.deepEqual(
    pending.answer.slice(0, 1).map((r) => [r.task, r.kind, r.holds]),
    [[3954, 'decide', [3955]]],
  );
  assert.equal(
    pending.answer.find((r) => r.task === 3950),
    undefined,
  );
  assert.ok(pending.answer.every((r) => Array.isArray(r.holds)));
  s.client.close();
});

test('requests.view answers the turn, the alerts, the rows put off and the counts in one read, and requests.pending agrees', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const pending = await s.client.call('requests.pending', {});
  const view = await s.client.call('requests.view', {});
  const turnOf = (p: typeof pending) => p.answer.filter((r) => r.kind !== 'note' && (!r.warning || r.warning.kind === 'review')).length;
  assert.equal(view.counts.turn, turnOf(pending));
  assert.equal(view.counts.turn, view.turn.length);
  assert.equal(
    Object.values(view.counts.by).reduce((n, k) => n + k, 0),
    view.counts.turn,
  );
  const handline = s.daemon.spaces.list().find((w) => w.name === 'handline')!.key;
  assert.deepEqual(view.counts.workspaces, { [handline]: view.counts.turn });
  assert.ok(view.turn.every((r) => r.workspace === handline));
  assert.ok(view.alerts.every((r) => r.need === 'alert') && view.turn.every((r) => r.need !== 'alert'));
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
    [turnOf(held), held.answer.some((r) => r.source === first.source && r.id === first.id), 'later' in held],
    [put.counts.turn, false, false],
  );
  const past = new Date(Date.now() - 1000).toISOString();
  await s.client.call('prefs.set', { changes: { nav: { later: { [key]: { until: past } } } }, request_id: 'l2' });
  const back = await s.client.call('requests.pending', {});
  assert.deepEqual([turnOf(back), (await s.client.call('requests.view', {})).later], [turnOf(pending), []]);
  await assert.rejects(s.client.call('requests.view', { decided_limit: 0 }));
  s.client.close();
});

test('a note is news, never put off: it stays in requests.pending while a later is set on it', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const agent = second(s.daemon, s.net, { role: 'agent', client: ARCH });
  await agent.start();
  const task = (await s.client.call('task.new', { owner: ARCH, title: 'work', body: 'b', request_id: 'n1' })).task;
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

test('an agent’s note on a draft waits on the draft: no note row until it is queued', async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  const agent = second(s.daemon, s.net, { role: 'agent', client: ARCH });
  await agent.start();
  const task = (await agent.call('task.new', { owner: ARCH, title: 'later', body: 'b', draft: true, request_id: 'd1' })).task;
  await agent.call('task.comment.add', { task, text: '<@human> heads up', request_id: 'd2' });
  const noted = async () => (await s.client.call('requests.pending', {})).answer.some((r) => r.kind === 'note' && r.task === task);
  assert.equal(await noted(), false);
  s.daemon.tasks.move({ tasks: [task] }, ['draft'], 'queued');
  assert.equal(await noted(), true);
  agent.close();
  s.client.close();
});

test("requests.view puts a workspace lead's row in its workspace by key, which a rename keeps", async () => {
  const s = setup({ client: 'boss' });
  s.daemon.tasks.verbs = true;
  await s.client.start();
  await s.client.call('workspace.create', { name: 'garden', request_id: 'cw1' });
  await until(() => s.daemon.sessions.get('garden')?.state === 'idle', 'lead idle');
  const lead = second(s.daemon, s.net, { client: 'garden' });
  await lead.start();
  const task = (await s.client.call('task.new', { owner: 'garden', title: 'a task', body: 'b', request_id: 'cw2' })).task;
  await lead.call('task.comment.add', { task, text: 'A or B?', turn: 'human', request_id: 'cw3' });
  await s.client.call('workspace.set', { workspace: 'garden', name: 'orchard', request_id: 'cw4' });
  const garden = s.daemon.spaces.list().find((w) => w.name === 'orchard')!.key;
  const view = await s.client.call('requests.view', {});
  assert.equal(view.counts.workspaces[garden], 1);
  assert.equal(view.turn.find((r) => r.task === task)?.workspace, garden);
  s.daemon.sessions.delete('garden'); // retired: the daemon keeps no agent row to place it by
  const gone = await s.client.call('requests.view', {});
  assert.equal(gone.counts.workspaces[garden], undefined);
  assert.equal(gone.turn.find((r) => r.task === task)?.workspace, null);
  lead.close();
  s.client.close();
});

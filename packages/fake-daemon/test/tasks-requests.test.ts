import { test } from 'node:test';
import assert from 'node:assert/strict';
import { second, setup, until } from '#src/helpers.ts';
import { REQUEST_SEEDS } from '#src/seeds-requests.ts';

const ARCH = 'handline.architect'; // local-ref-ok: a fixture agent name

test('a read marker counts the comments above it, and never moves back', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const agent = second(s.daemon, s.net, { role: 'agent', client: ARCH });
  await agent.start();
  const task = (await s.client.call('task.new', { owner: 'human', title: 'decide this', body: 'b', request_id: 'r1' })).task;
  await agent.call('task.comment.add', { task, text: 'first', request_id: 'r2' });
  await agent.call('task.comment.add', { task, text: 'second', request_id: 'r3' });
  const t = await s.client.call('task.get', { task });
  assert.deepEqual([t.unread, t.first_unread], [2, 1]);
  const before = await s.client.call('requests.view', {});
  assert.ok(!before.turn.some((r) => r.task === task), "a todo of the founder's own asks them nothing");
  await s.client.call('task.seen', { task, upto: 1, request_id: 'r4' });
  assert.deepEqual([(await s.client.call('task.get', { task })).unread, (await s.client.call('task.get', { task })).first_unread], [1, 2]);
  await s.client.call('task.seen', { task, upto: 0, request_id: 'r5' });
  assert.equal((await s.client.call('task.get', { task })).unread, 1, 'a lower number changes nothing');
  await s.client.call('task.seen', { task, request_id: 'r6' });
  assert.equal((await s.client.call('task.get', { task })).unread, 0);
  assert.equal((await agent.call('task.get', { task })).unread, 0, 'an agent sees none');
  agent.close();
  s.client.close();
});

test('requests.view holds an answer-needed item until it is answered', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const { turn } = await s.client.call('requests.view', {});
  assert.ok(turn.length > 0, 'the fixtures hold a permission ask and a decision');
  assert.ok(turn.every((r) => ['allow', 'decide', 'ask'].includes(r.kind)));
  const prompts = turn.filter((r) => r.prompt).map((r) => [r.source, r.prompt!.id === r.id, r.prompt!.tool, r.prompt!.command]);
  assert.deepEqual(prompts, [['prompt', true, 'Bash', 'rm -rf build']]);
  s.client.close();
});

test('tasks.list serves open and draft whole, and closed by cursor with done and discarded together', async () => {
  const s = setup({ client: 'boss' });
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

test('a discarded blocker holds the task for its reporter until unblocked', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const blocker = (await s.client.call('task.new', { owner: ARCH, title: 'blocker', body: 'b', request_id: 'hb1' })).task;
  const task = (await s.client.call('task.new', { owner: ARCH, title: 'waiting', body: 'b', blocked_by: blocker, request_id: 'hb2' })).task;
  await s.client.call('task.discard', { task: blocker, reason: 'not needed', request_id: 'hb3' });
  const held = await s.client.call('task.get', { task });
  assert.deepEqual(held.blocked_by, [blocker]);
  assert.equal(held.turns?.at(-1)?.on_pass, 'held');
  assert.match(held.block_reason ?? '', /was discarded/);
  await s.client.call('task.edit', { task, unblock: blocker, request_id: 'hb4' });
  const freed = await s.client.call('task.get', { task });
  assert.deepEqual(freed.blocked_by, []);
  assert.equal(freed.turns?.length, 0);
  s.client.close();
});

test('batch discards make one turn and leave a draft alone; done blockers stop blocking', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const first = (await s.client.call('task.new', { owner: ARCH, title: 'first', body: 'b', request_id: 'hc1' })).task;
  const second = (await s.client.call('task.new', { owner: ARCH, title: 'second', body: 'b', request_id: 'hc2' })).task;
  const task = (await s.client.call('task.new', { owner: ARCH, title: 'waiting', body: 'b', blocked_by: first, request_id: 'hc3' })).task;
  await s.client.call('task.edit', { task, blocked_by: second, request_id: 'hc4' });
  const draft = (
    await s.client.call('task.new', { owner: ARCH, title: 'draft', body: 'b', draft: true, blocked_by: first, request_id: 'hc5' })
  ).task;
  await s.client.call('task.discard', { tasks: [first, first, second], reason: 'not needed', request_id: 'hc6' });
  const held = await s.client.call('task.get', { task });
  assert.equal(held.turns?.length, 1);
  assert.match(held.turns[0].ask, new RegExp(`T${first}.*T${second}`));
  assert.equal(held.turns[0].ask.match(new RegExp(`T${first}`, 'g'))?.length, 1);
  const draftView = await s.client.call('task.get', { task: draft });
  assert.equal(draftView.state, 'draft');
  assert.equal(draftView.turns?.length ?? 0, 0);
  const finished = (await s.client.call('task.new', { owner: ARCH, title: 'finished', body: 'b', request_id: 'hc7' })).task;
  const after = (await s.client.call('task.new', { owner: ARCH, title: 'after', body: 'b', blocked_by: finished, request_id: 'hc8' })).task;
  await s.client.call('task.done', { task: finished, evidence: 'done', request_id: 'hc9' });
  assert.deepEqual((await s.client.call('task.get', { task: after })).blocked_by, []);
  s.client.close();
});

test('discard does not add a second turn for a reporter already below another turn', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  s.daemon.tasks.seed({
    id: 9001,
    from: ARCH,
    to: ARCH,
    title: 'dependent',
    state: 'queued',
    acting: 'p1',
    turns: [
      {
        agent: 'p1',
        by: ARCH,
        ask: 'existing',
        since: new Date().toISOString(),
        on_pass: null,
        evidence: null,
        edited: null,
        earlier: [],
        comment: null,
      },
    ],
    blockers: [{ task: 9002, reason: 'waiting' }],
  });
  s.daemon.tasks.seed({ id: 9002, from: ARCH, to: ARCH, title: 'blocker', state: 'queued' });
  await s.client.call('task.discard', { task: 9002, reason: 'not needed', request_id: 'hd1' });
  const task = await s.client.call('task.get', { task: 9001 });
  assert.equal(task.turns?.length, 1);
  assert.equal(task.turns?.[0].agent, 'p1');
  s.client.close();
});

test('discard makes a reporter’s deferred turn actionable', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  s.daemon.tasks.seed({
    id: 9011,
    from: 'p1',
    to: ARCH,
    title: 'dependent',
    state: 'queued',
    acting: 'p1',
    turnFrom: '2100-01-01T00:00:00Z',
    turns: [
      {
        agent: 'p1',
        by: ARCH,
        ask: 'earlier',
        since: '2020-01-01T00:00:00Z',
        on_pass: null,
        evidence: null,
        edited: null,
        earlier: [],
        comment: null,
      },
    ],
    blockers: [{ task: 9012, reason: 'waiting' }],
  });
  s.daemon.tasks.seed({ id: 9012, from: ARCH, to: ARCH, title: 'blocker', state: 'queued' });
  await s.client.call('task.discard', { task: 9012, reason: 'not needed', request_id: 'he1' });
  const row = s.daemon.tasks.find(9011);
  assert.equal(row.turnFrom, undefined);
  assert.match(row.turns![0].ask, /T9012/); // local-ref-ok: fixture task
  s.client.close();
});

test('requests.view lists the newest first, a row that holds work up too, and lists no draft, not even one queued work waits on', async () => {
  const s = setup({ client: 'boss' });
  REQUEST_SEEDS['held-turn'](s.daemon);
  await s.client.start();
  const { turn } = await s.client.call('requests.view', {});
  const at = turn.map((r) => r.last_at);
  assert.deepEqual(at, [...at].sort().reverse());
  const held = turn.findIndex((r) => r.task === 3954);
  assert.deepEqual([turn[held]?.kind, turn[held]?.holds], ['decide', [3955]]);
  assert.ok(held > 0, 'a newer row sits above the one that holds work up');
  assert.equal(
    turn.find((r) => r.task === 3950),
    undefined,
  );
  assert.ok(turn.every((r) => Array.isArray(r.holds)));
  s.client.close();
});

test('requests.view answers the turn, the alerts, the rows put off and the counts in one read', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const view = await s.client.call('requests.view', {});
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
  const first = view.turn.find((r) => ['task', 'comment', 'machine'].includes(r.source ?? '') && r.id);
  assert.ok(first, 'the fixtures hold a row that can be put off');
  const key = `${first.source}:${first.id}`;
  const until = new Date(Date.now() + 3_600_000).toISOString();
  await s.client.call('prefs.set', { changes: { nav: { later: { [key]: { until } } } }, request_id: 'l1' });
  const put = await s.client.call('requests.view', {});
  assert.deepEqual([put.later.map((r) => [r.id, r.later]), put.counts.turn], [[[first.id, { until }]], view.counts.turn - 1]);
  assert.ok(!put.turn.some((r) => r.source === first.source && r.id === first.id));
  const past = new Date(Date.now() - 1000).toISOString();
  await s.client.call('prefs.set', { changes: { nav: { later: { [key]: { until: past } } } }, request_id: 'l2' });
  const back = await s.client.call('requests.view', {});
  assert.deepEqual([back.counts.turn, back.later], [view.counts.turn, []]);
  await assert.rejects(s.client.call('requests.view', { decided_limit: 0 }));
  s.client.close();
});

test("requests.view puts a workspace lead's row in its workspace by key, which a rename keeps", async () => {
  const s = setup({ client: 'boss' });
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

test('a task whose row the founder put off waits on later in task.get, with its Later, until it comes back', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const byAgent = true;
  const task = s.daemon.tasks.create({ owner: 'human', title: 'pick one', body: 'A or B' }, ARCH, byAgent);
  s.daemon.tasks.comment({ p: { task, text: 'A or B?', turn: 'human' }, op: 'add', person: ARCH, agent: true });
  assert.equal((await s.client.call('task.get', { task })).waiting?.on, 'founder');
  const until = new Date(Date.now() + 3_600_000).toISOString();
  await s.client.call('prefs.set', { changes: { nav: { later: { [`task:${task}`]: { until } } } }, request_id: 'l1' });
  const put = (await s.client.call('task.get', { task })).waiting;
  assert.deepEqual([put?.on, put?.later], ['later', { until }]);
  const past = new Date(Date.now() - 1000).toISOString();
  await s.client.call('prefs.set', { changes: { nav: { later: { [`task:${task}`]: { until: past } } } }, request_id: 'l2' });
  assert.equal((await s.client.call('task.get', { task })).waiting?.on, 'founder');
  const held = s.daemon.tasks.create({ owner: ARCH, title: 'held', body: 'b' }, 'human', !byAgent);
  s.daemon.tasks.comment({ p: { task: held, text: 'Which one?', turn: 'human' }, op: 'add', person: ARCH, agent: true });
  const turn = await s.client.call('task.get', { task: held });
  assert.deepEqual(
    [turn.acting, turn.waiting?.on],
    [s.client.hello?.caller.key, 'founder'],
    "an agent's task with the viewer's turn on top",
  );
  await s.client.call('prefs.set', { changes: { nav: { later: { [`task:${held}`]: { until } } } }, request_id: 'l3' });
  assert.deepEqual((await s.client.call('task.get', { task: held })).waiting?.later, { until });
  s.client.close();
});

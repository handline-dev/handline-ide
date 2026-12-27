import { test } from 'node:test';
import assert from 'node:assert/strict';
import { FakeDaemon } from '#src/daemon.ts';
import { ALL, applySeeds, BY_NAME, SEEDS } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('Approve saves its note with images and sends it to the finisher only once', async (context) => {
  const { client, daemon } = setup();
  context.after(() => client.close());
  applySeeds(daemon, 'story-review');
  await client.start();
  const task = 9411;
  const before = await client.call('task.get', { task });
  const ready = before.review!;
  const finisher = before.turns!.at(-1)!.by;
  const image = Buffer.from([0x89, 0x50, 0x4e, 0x47]);
  const upload = await client.call('attachment.put', {
    name: 'badge.png',
    mime: 'image/png',
    bytes: image.length,
    data: image.toString('base64'),
  });
  const attachment = upload.attachment!;
  const note = `Keep the badge round.\n![Badge](attachment:${attachment.id})`;
  const sent = context.mock.method(daemon.chat, 'seed');
  await assert.rejects(
    client.call('task.comment.delete', { task, comment: ready.comment }),
    /edit it instead; the turn comes off with its answer/,
  );
  await assert.rejects(client.call('task.ok', { task, ready: ready.comment + 1, note }), /a newer result came: look again/);
  assert.deepEqual(await client.call('task.get', { task }), before);
  assert.equal(sent.mock.callCount(), 0);

  await client.call('task.ok', { task, ready: ready.comment, note: ` ${note} ` });
  const approved = await client.call('task.get', { task });
  assert.deepEqual(approved.decided, {
    at: approved.decided?.at,
    ask: before.comments.find((comment) => comment.id === ready.comment)?.text,
    asked_by: finisher,
    answer: note,
    verdict: 'approved',
  });
  const requests = await client.call('requests.view', {});
  assert.deepEqual(requests.decided.find((row) => row.task?.id === task)?.task?.decided, approved.decided);
  assert.equal(approved.review?.ok, true);
  assert.equal(approved.to, ready.land_by);
  assert.notEqual(approved.to, finisher);
  assert.equal(approved.comments.length, before.comments.length + 1);
  const comment = approved.comments.at(-1)!;
  assert.equal(comment.author, 'p1');
  assert.equal(comment.text, note);
  assert.deepEqual(comment.parts?.at(-1), { image: attachment, caption: 'Badge' });
  assert.equal(comment.readers?.length, 1);
  const reader = comment.readers[0];
  assert.equal(reader.agent, finisher);
  assert.deepEqual(sent.mock.calls[0].arguments, [
    finisher,
    { from: 'sys', to: finisher, body: `T${task} approved by <@p1> (comment ${comment.id}): ${note}` },
  ]);
  assert.equal(reader.request, sent.mock.calls[0].result);
  await assert.rejects(client.call('task.ok', { task, ready: ready.comment, note }), /Already approved/);
  assert.equal(sent.mock.callCount(), 1);

  await client.call('task.comment.edit', { task, comment: ready.comment, text: 'Updated finish.' });
  await client.call('task.comment.edit', { task, comment: comment.id, text: 'Updated approval.' });
  const edited = { ...approved.decided, ask: 'Updated finish.', answer: 'Updated approval.' };
  assert.deepEqual((await client.call('task.get', { task })).decided, edited);
  const updatedRequests = await client.call('requests.view', {});
  assert.deepEqual(updatedRequests.decided.find((row) => row.task?.id === task)?.task?.decided, edited);
});

test('Send back keeps the Ready finisher when the result comment is gone', async (context) => {
  const { client, daemon } = setup();
  context.after(() => client.close());
  applySeeds(daemon, 'story-review');
  await client.start();
  const task = 9411;
  const before = await client.call('task.get', { task });
  const ready = before.review!;
  const finisher = before.turns!.at(-1)!.by;
  const ask = 'One more thing to check.';
  const comment = daemon.tasks.comment({ p: { task, text: ask }, op: 'add', person: finisher, agent: true });
  daemon.tasks.turnPush({ task, comment, ask, agent: finisher });
  await client.call('task.comment.delete', { task, comment: ready.comment });

  const note = 'Make the badge round.';
  await client.call('task.redo', { task, ready: ready.comment, note });
  const back = await client.call('task.get', { task });
  assert.deepEqual(back.decided, { at: back.decided?.at, ask: '', asked_by: finisher, answer: note, verdict: 'sent_back' });
  const requests = await client.call('requests.view', {});
  assert.deepEqual(requests.decided.find((row) => row.task?.id === task)?.task?.decided, back.decided);
});

test('Send back keeps the pictures sent with its note on the comment, and refuses an id that is not one', async (context) => {
  const { client, daemon } = setup();
  context.after(() => client.close());
  applySeeds(daemon, 'story-review');
  await client.start();
  const task = 9411;
  await assert.rejects(client.call('task.redo', { task, note: 'x', images: ['not-an-id'], request_id: 'redo-img-bad' }), /images/);
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
  const put = await client.call('attachment.put', {
    name: 'a.png',
    mime: 'image/png',
    bytes: png.length,
    data: png.toString('base64'),
    request_id: 'put-redo',
  });
  const id = put.attachment!.id;
  await client.call('task.redo', { task, note: 'Make the badge round.', images: [id], request_id: 'redo-img' });
  const back = await client.call('task.get', { task });
  assert.ok(back.comments?.some((entry) => entry.text.includes(`![](attachment:${id})`)));
});

test('an unknown seed is refused with the known names', () => {
  assert.throws(() => applySeeds(new FakeDaemon(), 'nope'), /known: inbox-terminal/);
});

test('inbox-terminal and proposals come through the ordinary methods', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'inbox-terminal,proposals');
  await client.start();
  const inbox = await client.call('inbox.list', {});
  assert.ok(inbox.items.some((i) => i.fix === 'open_terminal' && i.agent));
  const { proposals } = await client.call('proposal.list', {});
  const raised = proposals.slice(1);
  assert.deepEqual(
    raised.map((p) => p.kind),
    ['add', 'settings', 'retire', 'run', 'run', 'run', 'run', 'run', 'run', 'settings', 'rules'],
  );
  assert.equal(raised[0].asked?.group, 'Builders');
  assert.equal(raised[1].asked?.sets?.model, 'opus');
  client.close();
});

test('chat-actions puts the OK and No buttons on a message', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'chat-actions');
  await client.start();
  const { messages } = await client.call('chat.page', { agent: 'handline.architect' }); // local-ref-ok: a fake agent
  const keys = messages
    .flatMap((m) => m.actions ?? [])
    .map((a) => a.key)
    .sort();
  assert.deepEqual(keys, ['no', 'ok']);
  client.close();
});

test('tasks-200 seeds 200 tasks, and all switches on every seed but those asked for by name', () => {
  const d = new FakeDaemon();
  assert.deepEqual(applySeeds(d, 'all'), ALL);
  assert.ok(BY_NAME.every((n) => !ALL.includes(n) && n in SEEDS));
  assert.equal(d.tasks.find(6000).id, 6000);
  assert.equal(d.tasks.find(6199).id, 6199);
});

test('with every seed on, tasks.list holds one row per id in each state, and a closed row has its done time', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'all');
  await client.start();
  for (const state of ['open', 'draft', 'closed'] as const) {
    const { items } = await client.call('tasks.list', { state, limit: 1000, ...(state === 'closed' && { order: 'closed' as const }) });
    const ids = items.map((t) => t.id);
    assert.deepEqual(ids, [...new Set(ids)], state);
    if (state === 'closed')
      assert.ok(
        items.every((t) => t.done),
        'a closed row without a done time',
      );
  }
  client.close();
});

test('a scene that states a task again replaces its row: nothing the earlier scene set stays behind', () => {
  const d = new FakeDaemon();
  applySeeds(d, 'alongside-waiting,alongside');
  const t = d.tasks.find(9457);
  assert.equal(t.state, 'done');
  assert.ok(t.done);
  assert.equal(t.acting, undefined);
  assert.equal(t.turns, undefined);
});

test('review: a task tagged review whose first comment names two pictures the daemon serves', () => {
  const daemon = new FakeDaemon();
  applySeeds(daemon, 'review');
  const { comments } = daemon.tasks.get({ task: 9301 });
  const images = comments[0].parts!.flatMap((p) => ('image' in p ? [p.image.id] : []));
  assert.equal(images.length, 2);
  assert.equal(daemon.uploads.get({ id: images[0] }).mime, 'image/png');
});

test('chat-actions: the open task the founder owns has a body, a time box, four comments (one a later step) and a running stretch', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'chat-actions');
  await client.start();
  const t = await client.call('task.get', { task: 6902 });
  assert.equal(t.state, 'doing');
  assert.equal(t.comments.length, 4);
  assert.equal(t.comments[2]?.later_open, true);
  assert.ok(t.body.includes('three steps'));
  client.close();
});

test('story seeds a story with five drafts, each waiting on the one before', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'story');
  await client.start();
  const story = await client.call('task.get', { task: 9400 });
  assert.deepEqual(
    story.subtasks.map((s) => [s.id, s.state]),
    [9401, 9402, 9403, 9404, 9405].map((id) => [id, 'draft']),
  );
  const asked = await client.call('task.get', { task: 9405 });
  assert.equal(asked.turns?.at(-1)?.agent, 'p1');
  assert.equal((await client.call('task.get', { task: 9403 })).blockers[0]?.task, 9402);
  client.close();
});

test('story-review seeds a sub-task Ready for you with pictures and a video, and one working after a Send back; Approve and Send back answer it', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'story-review');
  await client.start();
  const story = await client.call('task.get', { task: 9410 });
  assert.deepEqual(
    story.subtasks.map((s) => [s.id, s.review?.ready, s.review?.redo]),
    [
      [9411, true, 0],
      [9412, false, 1],
      [9413, false, 0],
    ],
  );
  const ready = await client.call('task.get', { task: 9411 });
  assert.equal(ready.turns?.at(-1)?.agent, 'p1');
  const row = (await client.call('requests.view', {})).turn.find((r) => r.task === 9411);
  assert.equal(row?.ask?.split('\n')[0], 'Each chat shows how many messages are unread'); // a Ready leads with its summary line
  const files = ready.comments.find((m) => m.id === ready.review?.comment)?.files ?? [];
  const video = files.find((f) => f.kind === 'video');
  assert.deepEqual(
    files.map((f) => f.kind),
    ['image', 'image', 'image', 'video'],
  );
  assert.equal(video?.poster, files[2]?.id);
  const listed = await client.call('task.changes', { task: 9411 });
  const code = await client.call('task.changes', { task: 9411, files: listed.files.map(({ repo, path }) => ({ repo, path })) });
  assert.ok(code.diff.includes('unread.ts') && !code.diff.includes('Worktrees.tsx') && code.commits.length === 1, code.diff); // its commit, not what is checked out
  const got = await client.call('attachment.get', { id: video.id });
  assert.equal(Buffer.from(got.data, 'base64').subarray(4, 8).toString(), 'ftyp');

  await assert.rejects(client.call('task.ok', { task: 9412, request_id: 'ok-9412' }), /not Ready/);
  await assert.rejects(client.call('task.redo', { task: 9411, note: ' ', request_id: 'redo-0' }), /note/);
  await client.call('task.comment.add', { task: 9411, text: 'Why the yellow?', request_id: 'ask-9411' });
  const asked = await client.call('task.get', { task: 9411 });
  assert.deepEqual([asked.review?.ready, asked.turns], [true, ready.turns]); // a question to the assignee: still Ready
  await assert.rejects(client.call('task.turn.pop', { task: 9411, outcome: 'pass', request_id: 'pop-9411' }), /Approve or Send back/);
  const shown = ready.review!.comment;
  await assert.rejects(client.call('task.ok', { task: 9411, ready: 0, request_id: 'ok-bad' }), /ready/);
  await assert.rejects(client.call('task.redo', { task: 9411, ready: 1.5, note: 'x', request_id: 'redo-bad' }), /ready/);
  await assert.rejects(client.call('task.ok', { task: 9411, ready: shown + 1, request_id: 'ok-old' }), /a newer result came: look again/);
  await assert.rejects(
    client.call('task.redo', { task: 9411, ready: shown + 1, note: 'x', request_id: 'redo-old' }),
    /a newer result came: look again/,
  );
  await assert.rejects(
    client.call('task.comment.add', { task: 9411, text: 'Land it.', owner: 'handline.architect', request_id: 'give-land' }), // local-ref-ok
    /Approve hands it to/,
  );
  await assert.rejects(client.call('task.redo', { task: 9411, note: 'x', to: 'p1', request_id: 'redo-person' }), {
    message: 'to is an agent',
    data: { code: 'bad_request', field: 'to' },
  });
  await assert.rejects(client.call('task.redo', { task: 9411, note: 'x', to: 'nobody', request_id: 'redo-nobody' }), {
    message: 'no agent named nobody',
    data: { code: 'not_found', what: 'agent', name: 'nobody' },
  });
  const sent = await client.call('task.redo', { task: 9411, ready: shown, note: 'Make the badge round.', request_id: 'redo-9411' });
  assert.match(sent.said, /^T9411 sent back to \S+ \(1×\)$/);
  const back = await client.call('task.get', { task: 9411 });
  assert.deepEqual([back.review?.ready, back.review?.redo, back.turns?.length ?? 0], [false, 1, 0]);

  daemon.tasks.find(9412).review = { ...daemon.tasks.find(9412).review!, ready: true };
  const finisher = daemon.tasks.find(9412).to;
  const okd = await client.call('task.ok', { task: 9412, request_id: 'ok-9412b' });
  assert.equal(okd.said, 'T9412 is approved: handed to handline.architect to merge'); // local-ref-ok
  const merged = await client.call('task.get', { task: 9412 });
  assert.deepEqual([merged.to, merged.review?.ok, merged.review?.ready], ['handline.architect', true, false]); // local-ref-ok
  const requests = await client.call('requests.view', {});
  const sentBack = requests.decided.find((row) => row.task?.id === 9411)?.task?.decided;
  const approved = requests.decided.find((row) => row.task?.id === 9412)?.task?.decided;
  assert.deepEqual(sentBack, back.decided);
  assert.deepEqual(approved, merged.decided);
  assert.deepEqual([sentBack?.verdict, sentBack?.answer, sentBack?.asked_by], ['sent_back', 'Make the badge round.', back.to]);
  assert.deepEqual([approved?.verdict, approved?.answer, approved?.asked_by], ['approved', '', finisher]);
  assert.notEqual(approved?.asked_by, merged.to);

  assert.ok(typeof sent.comment === 'number');
  await client.call('task.comment.edit', { task: 9411, comment: sent.comment, text: 'Make the badge smaller.' });
  const edited = { ...back.decided, answer: 'Make the badge smaller.' };
  assert.deepEqual((await client.call('task.get', { task: 9411 })).decided, edited);
  const updatedRequests = await client.call('requests.view', {});
  assert.deepEqual(updatedRequests.decided.find((row) => row.task?.id === 9411)?.task?.decided, edited);
  await client.call('task.comment.delete', { task: 9411, comment: sent.comment });
  await client.call('task.comment.add', { task: 9411, text: 'A separate comment.' });
  assert.deepEqual((await client.call('task.get', { task: 9411 })).decided, { ...edited, answer: '' });

  const ask = 'Which color?';
  daemon.tasks.turnPush({ task: 9411, comment: 0, ask, agent: back.to });
  await client.call('task.comment.add', { task: 9411, text: 'Blue.', request_id: 'answer-color' });
  const after = await client.call('requests.view', {});
  const answered = after.decided.find((row) => row.task?.id === 9411)?.task?.decided;
  assert.deepEqual(answered, { at: answered?.at, ask, asked_by: back.to, answer: 'Blue.' });
  client.close();
});

test('the town has billing speak in turn, a line every few ticks, and the script still ends', () => {
  const d = new FakeDaemon();
  applySeeds(d, 'town');
  for (let i = 0; i < 12; i++) d.tick();
  const said = d.chat.drawn().filter((m) => m.from.startsWith('billing'));
  assert.deepEqual(
    said.map((m) => [m.from, m.to]),
    [
      ['billing', 'billing.web'],
      ['billing.web', 'billing'],
    ],
  );
  d.settle();
});

test('seats-busy and alongside list no workspace of a temp: each temp is in its hirer’s workspace', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'seats-busy,alongside');
  await client.start();
  const { workspaces } = await client.call('workspaces.list', {});
  assert.deepEqual(
    workspaces.map((w) => w.name).filter((n) => /^a\d+$/.test(n)),
    [],
  );
  const { agents } = await client.call('agents.list', {});
  const ws = (key: string) => agents.find((a) => a.key === key)?.workspace;
  for (const temp of ['a5', 'a6']) assert.equal(ws(temp), ws('handline.auditor')); // local-ref-ok, the fake's hirer
  for (const temp of ['a7', 'a8', 'a9']) assert.equal(ws(temp), ws('handline.architect')); // local-ref-ok
  client.close();
});

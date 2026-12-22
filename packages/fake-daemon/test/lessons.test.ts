import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';
import { LEARNING_SEEDS } from '#src/seeds-learning.ts';
import { newSession } from '#src/session.ts';

test('lessons.list shows an agent its live lessons, and lesson.remove takes one away', async () => {
  const { daemon, client } = setup();
  await client.start();
  daemon.tasks.lessons.set('a3', [
    {
      id: 1,
      agent: 'a3',
      text: 'show the screen in both themes',
      task: 12,
      created_at: '2026-11-18T00:00:00Z',
      count: 1,
      created_by: 'a3',
    },
    { id: 2, agent: 'a3', text: 'say what is left out', created_at: '2026-11-18T00:01:00Z', count: 1, created_by: 'a3' },
  ]);
  const before = await client.call('lessons.list', { agent: 'a3' });
  assert.deepEqual(
    before.items.map((l) => l.id),
    [1, 2],
  );
  assert.ok(before.bytes > 0 && before.cap === 3072);
  await client.call('lesson.remove', { id: 1, request_id: 'r1' });
  assert.deepEqual(
    (await client.call('lessons.list', { agent: 'a3' })).items.map((l) => l.id),
    [2],
  );
  await assert.rejects(client.call('lesson.remove', { id: 1, request_id: 'r2' }), (e: RpcError) => e.data?.what === 'lesson');
});

test("task.get's timeline has a row for each lesson added on the task, removed later or not", async () => {
  const { daemon, client } = setup();
  await client.start();
  const task = (await client.call('tasks.list', {})).items[0].id;
  daemon.tasks.lessons.set('a3', [
    { id: 1, agent: 'a3', text: 'show the screen in both themes', task, created_at: '2026-11-18T00:00:00Z', count: 1, created_by: 'a3' },
    { id: 2, agent: 'a3', text: 'on no task', created_at: '2026-11-18T00:01:00Z', count: 1, created_by: 'a3' },
  ]);
  const rows = async () =>
    (await client.call('task.get', { task })).timeline.filter((r) => r.kind === 'lesson').map((r) => [r.who, r.text]);
  assert.deepEqual(await rows(), [['a3', 'show the screen in both themes']]);
  await client.call('lesson.remove', { id: 1, request_id: 'r1' });
  assert.deepEqual(await rows(), [['a3', 'show the screen in both themes']], 'a removed lesson stays in the history');
});

test("lessons.list of human is the founder's preferences, measured under their own heading", async () => {
  const { daemon, client } = setup();
  await client.start();
  daemon.tasks.lessons.set('p1', [
    {
      id: 3,
      agent: 'p1',
      text: 'write in Korean (the founder, comment 7)',
      created_at: '2026-11-18T00:00:00Z',
      count: 1,
      created_by: 'a3',
    },
  ]);
  const got = await client.call('lessons.list', { agent: 'human' });
  assert.deepEqual(
    got.items.map((l) => l.id),
    [3],
  );
  assert.ok(got.bytes > "# The owner's preferences".length);
});

test('owner rule reviews use the target owner and the scope of the agent a temp learns from', async () => {
  const { daemon, client } = setup();
  await client.start();
  const architect = 'handline.architect'; // local-ref-ok
  const auditor = 'handline.auditor'; // local-ref-ok
  const fixture = daemon.sessions.get(architect)!.fx;
  daemon.sessions.set('a20', newSession({ ...fixture, name: 'a20', view: { hired_from: architect } }, daemon.iso()));
  daemon.sessions.set('a21', newSession({ ...fixture, name: 'a21', view: { hired_from: architect, owner: 'p2' } }, daemon.iso()));
  daemon.sessions.set('a22', newSession({ ...fixture, name: 'a22', view: {} }, daemon.iso()));

  const rule = (id: number, agent: string, text: string) => ({
    id,
    agent,
    text,
    count: 1,
    created_at: '2026-11-18T00:00:00Z',
    created_by: agent,
  });
  const common = rule(1, 'p1', 'Keep labels short.');
  const design = { ...rule(2, 'p1', 'Show both themes.'), count: 3, quote: { text: 'Both themes.', comment: 8, task: 12 }, task: 12 };
  const audit = rule(3, 'p1', 'Check the edge cases.');
  const pending = rule(4, 'p1', 'Use clear names.');
  const seat = rule(5, 'p2', 'Show the full diff.');
  const otherSeat = rule(6, 'p2', 'Report the test result.');
  daemon.tasks.lessons.set('p1', [common, design, audit, pending]);
  daemon.tasks.lessons.set('p2', [seat, otherSeat]);
  daemon.tasks.storedRuleText.set(design.id, 'Show both themes. (said 3 times; "Both themes.", comment 8)');
  daemon.tasks.ruleRosters.set('p1', new Set([architect, auditor]));
  daemon.tasks.ruleRosters.set('p2', new Set(['a21']));
  daemon.tasks.ruleScopes.set(common.id, ['all']);
  daemon.tasks.ruleScopes.set(design.id, [architect]);
  daemon.tasks.ruleScopes.set(audit.id, [auditor]);
  daemon.tasks.ruleScopes.set(seat.id, ['a21']);
  daemon.tasks.ruleScopes.set(otherSeat.id, ['a23']);

  const review = (agent: string) => client.call('lessons.list', { agent, owner_rules: true });
  const heading =
    "# The owner's preferences\nWhat the owner said they want, kept by the agents who work for them. Follow them on every task.";
  const designReview = {
    agent: 'p1',
    items: [common, design, pending],
    cap: 24 * 1024,
    bytes: Buffer.byteLength(
      `${heading}\n- Keep labels short.\n- Show both themes. (said 3 times; "Both themes.", comment 8) (T${design.task})\n- Use clear names.`,
    ),
  };
  assert.deepEqual(await review(architect), designReview);
  assert.deepEqual(await review('a20'), designReview);
  assert.deepEqual((await review(auditor)).items, [common, audit, pending]);
  assert.equal((await review('a21')).agent, 'p2');
  assert.deepEqual((await review('a21')).items, [seat]);
  const inventory = await client.call('lessons.list', { agent: 'human' });
  assert.deepEqual(inventory.items, [common, design, audit, pending]);
  assert.deepEqual(await review('a22'), inventory);
  await assert.rejects(review('human'), (e: RpcError) => e.data?.field === 'agent');
});

test("the learning seed's founder rules carry their count and a quote that opens its comment", async () => {
  const { daemon, client } = setup();
  await client.start();
  LEARNING_SEEDS.learning(daemon);
  const items = (await client.call('lessons.list', { agent: 'human' })).items;
  const quoted = items.find((l) => l.quote?.comment != null)!;
  assert.ok(quoted.count > 1);
  const comments = (await client.call('task.get', { task: quoted.quote!.task! })).timeline.filter((r) => r.kind === 'comment');
  assert.ok(
    comments.some((r) => r.comment === quoted.quote!.comment),
    'the quote names a comment the task has',
  );
  assert.ok(items.some((l) => l.quote?.message?.startsWith('msg_')) && items.some((l) => !l.quote && l.count === 1));
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applySeeds } from '#src/seeds.ts';
import { second, setup } from '#src/helpers.ts';

const AGENT = 'handline.architect'; // local-ref-ok: the fake's seeded agents

type Said = { said: string };

test("a person's @handle in the founder's comment puts that person's turn on top and people.list identifies the task", async () => {
  const s = setup({ client: 'boss' });
  const mia = s.daemon.people.add({ display_name: 'Mia', role: 'member' });
  const lee = s.daemon.people.add({ display_name: 'Lee', role: 'member' });
  await s.client.start();
  const worker = second(s.daemon, s.net, { client: AGENT, role: 'agent', name: AGENT });
  await worker.start();
  const task = (await s.client.call('task.new', { owner: AGENT, title: 'a task', body: 'build it', request_id: 'm1' })).task;
  await worker.call('task.comment.add', { task, text: 'A or B?', turn: 'human', request_id: 'm2' });

  const told: string[] = [];
  s.client.onEvent((event) => told.push(event.type));
  await s.client.subscribe(['people']);
  const r = (await s.client.call('task.comment.add', { task, text: '@mia which do you like?', request_id: 'm3' })) as Said;
  assert.match(r.said, new RegExp(`it waits on <@${mia}>`));
  const t = await s.client.call('task.get', { task });
  assert.deepEqual(
    (t.turns ?? []).map((u) => [u.agent, u.by]),
    [
      ['human', AGENT],
      [mia, 'human'],
    ],
  );
  assert.equal(t.acting, mia);
  const { people } = await s.client.call('people.list', {});
  assert.deepEqual(people.find((p) => p.key === mia)?.waits, { on_you: [], on_them: [task] });
  assert.equal(people.find((p) => p.key === 'human')?.waits, undefined); // the reader's own row
  assert.deepEqual(people.find((p) => p.key === lee)?.waits, { on_you: [], on_them: [] });
  assert.deepEqual(told, ['people.changed']);

  // each person named gets a turn of their own; one already asked is not asked again
  const two = (await s.client.call('task.comment.add', { task, text: '@lee @mia and you?', request_id: 'm4' })) as Said;
  assert.match(two.said, new RegExp(`it waits on <@${lee}>`));
  assert.deepEqual(
    s.daemon.tasks.find(task).turns?.map((u) => u.agent),
    ['human', mia, lee],
  );

  // no room for the turns: no one is asked, and the founder's turn stays
  s.daemon.people.add({ display_name: 'Kim', role: 'member' });
  const other = (await s.client.call('task.new', { owner: AGENT, title: 'b', body: 'b', request_id: 'm5' })).task;
  await worker.call('task.comment.add', { task: other, text: 'which?', turn: 'human', request_id: 'm6' });
  await s.client.call('task.comment.add', { task: other, text: '@mia look', request_id: 'm7' });
  const over = (await s.client.call('task.comment.add', { task: other, text: '@lee @kim and you', request_id: 'm8' })) as Said;
  assert.match(over.said, /no one named gets a turn: .* more than 3 turns/);
  assert.deepEqual(
    s.daemon.tasks.find(other).turns?.map((u) => u.agent),
    ['human', mia],
  );
  worker.close();
  s.client.close();
});

test("an agent's comment naming a person, a comment with a turn, and a task Ready or waiting on a run proposal move no person's turn", async () => {
  const s = setup({ client: 'boss' });
  applySeeds(s.daemon, 'run-asks');
  const mia = s.daemon.people.add({ display_name: 'Mia', role: 'member' });
  await s.client.start();
  const worker = second(s.daemon, s.net, { client: AGENT, role: 'agent', name: AGENT });
  await worker.start();
  const task = (await s.client.call('task.new', { owner: AGENT, title: 'a task', body: 'build it', request_id: 'n1' })).task;
  await worker.call('task.comment.add', { task, text: '@mia for you to know', request_id: 'n2' });
  assert.deepEqual(s.daemon.tasks.find(task).turns ?? [], []);
  await s.client.call('task.comment.add', { task, text: '@mia over to me', turn: 'human', request_id: 'n3' });
  assert.deepEqual(
    s.daemon.tasks.find(task).turns?.map((u) => u.agent),
    ['human'],
  );

  const run = (await s.client.call('task.comment.add', { task: 9403, text: '@mia can you look', request_id: 'n4' })) as Said;
  assert.match(run.said, /no one named gets a turn: .* waits on a run proposal/);
  assert.ok(!s.daemon.tasks.find(9403).turns?.some((u) => u.agent === mia));

  const t = s.daemon.tasks.find(task);
  t.review = { ...(t.review ?? {}), ready: true } as typeof t.review;
  const ready = (await s.client.call('task.comment.add', { task, text: '@mia look first', request_id: 'n5' })) as Said;
  assert.match(ready.said, /no one named gets a turn: .* is Ready for/);
  assert.deepEqual(
    s.daemon.tasks.find(task).turns?.map((u) => u.agent),
    ['human'],
  );
  worker.close();
  s.client.close();
});

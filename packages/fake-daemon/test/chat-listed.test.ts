import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';
import { newSession } from '#src/session.ts';

test("an agent's chat lists by sender kind, not by whether the sender has a session", async () => {
  const { daemon, client } = setup();
  await client.start();
  const agent = 'handline.architect';
  const other = 'handline.gone'; // an agent with no session: retired, or never started in the fake
  const seeded = ['agent task', 'agent say', 'person say', 'person task', 'board'];
  const task = { kind: 'task' as const, tasks: [{ id: 7, title: 't' }] };
  daemon.chat.seed(agent, { body: 'agent task', from: other, to: agent, ...task });
  daemon.chat.seed(agent, { body: 'agent say', from: other, to: agent });
  daemon.chat.seed(agent, { body: 'person say', from: 'human', to: agent });
  daemon.chat.seed(agent, { body: 'person task', from: 'human', to: agent, ...task });
  daemon.chat.seed(agent, { body: 'board', from: 'sys', to: agent });
  const got = (await client.call('chat.page', { agent })).messages
    .map((m) => m.body)
    .filter((b) => seeded.includes(b))
    .sort();
  assert.deepEqual(got, ['agent task', 'person say']);
});

test("an agent's chat and a person's view of a task leave out the talk between the agent and its own temps", async () => {
  const { daemon, client } = setup();
  await client.start();
  const agent = 'handline.architect';
  const fx = daemon.sessions.get(agent)!.fx;
  daemon.sessions.set('a7', newSession({ ...fx, name: 'a7', view: { hired_from: agent } }, new Date().toISOString()));
  const task = { kind: 'task' as const, tasks: [{ id: 7, title: 't' }] };
  daemon.chat.seed(agent, { body: 'temp note', from: 'a7', to: agent });
  daemon.chat.seed(agent, { body: 'temp hands back', from: 'a7', to: agent, ...task });
  daemon.chat.seed(agent, { body: 'to own temp', from: agent, to: 'a7' });
  daemon.chat.seed(agent, { body: 'to another', from: agent, to: 'handline.auditor' });
  daemon.chat.seed('handline.auditor', { body: 'temp gives another a task', from: 'a7', to: 'handline.auditor', ...task });
  const bodies = (ms: { body: string }[]) => ms.map((m) => m.body).filter((b) => b.includes('temp') || b === 'to another');
  assert.deepEqual(bodies((await client.call('chat.page', { agent })).messages), ['to another']);
  const another = await client.call('chat.page', { agent: 'handline.auditor' }); // local-ref-ok: a fake agent
  assert.deepEqual(bodies(another.messages), ['temp gives another a task']);
  assert.deepEqual(bodies((await client.call('chat.search', { query: 'temp' })).messages), ['temp gives another a task']);

  const at = new Date().toISOString();
  const handoffLog = [
    { at, who: `${agent} → a7`, text: 'take it' },
    { at, who: 'a7 → handline.auditor', text: 'land it' },
  ];
  daemon.tasks.seed({ id: 7, from: 'human', to: 'a7', title: 't', state: 'doing', handoffLog });
  daemon.tasks.comment({ p: { task: 7, text: 'a question' }, op: 'add', person: 'a7', agent: true });
  daemon.tasks.comment({ p: { task: 7, text: 'an answer <@a7>' }, op: 'add', person: agent, agent: true });
  daemon.tasks.comment({ p: { task: 7, text: '<@a7> <@handline.auditor> look' }, op: 'add', person: agent, agent: true });
  daemon.tasks.comment({ p: { task: 7, text: '<@human> done' }, op: 'add', person: agent, agent: true });
  const got = await client.call('task.get', { task: 7 });
  assert.deepEqual(
    got.comments.map((m) => m.text),
    ['<@a7> <@handline.auditor> look', '<@human> done'],
  );
  assert.deepEqual(
    got.timeline.filter((r) => r.kind === 'handoff').map((r) => r.who),
    ['a7 → handline.auditor'],
  );
  assert.equal(got.unread, 2);
  assert.equal(daemon.tasks.get({ task: 7 }, { agent: true }).comments.length, 4); // an agent still reads them all
});

test("a person's view keeps a temp's comment put before them: its Ready, with its files, and one that gives them the turn", async () => {
  const { daemon, client } = setup();
  await client.start();
  const agent = 'handline.ui';
  const fx = daemon.sessions.get('handline.architect')!.fx;
  daemon.sessions.set('a7', newSession({ ...fx, name: 'a7', view: { hired_from: agent } }, new Date().toISOString()));
  daemon.tasks.seed({ id: 8, from: 'human', to: agent, title: 't', state: 'doing' });
  daemon.tasks.comment({ p: { task: 8, text: 'for ui' }, op: 'add', person: 'a7', agent: true });
  const pic = { id: 'f1', kind: 'image' as const, name: 'after.png', mime: 'image/png' as const, bytes: 3 };
  const ready = daemon.tasks.commentWithFiles({ task: 8, author: 'a7', text: 'Ready: pictures', files: [pic] });
  daemon.tasks.find(8).review = {
    ready: true,
    land_by: 'handline.lander',
    comment: ready,
    at: new Date().toISOString(),
    redo: 0,
    ok: false,
  };
  daemon.tasks.comment({ p: { task: 8, text: 'which one?', turn: 'human' }, op: 'add', person: 'a7', agent: true });
  daemon.tasks.comment({ p: { task: 8, text: 'or this one?', turn: 'human' }, op: 'add', person: 'a7', agent: true }); // moves the turn to it
  const t = daemon.tasks.find(8);
  t.turns = []; // the turn is gone; what it was given with stays
  t.turnLog = [];
  const got = await client.call('task.get', { task: 8 });
  assert.deepEqual(
    got.comments.map((m) => m.text),
    ['Ready: pictures', 'which one?', 'or this one?'],
  );
  assert.equal(got.comments[0].files?.[0]?.name, 'after.png');
  assert.equal(got.unread, 3);
});

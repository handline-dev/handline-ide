import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { second, setup } from '#src/helpers.ts';

const ARCH = 'handline.architect';
const code = (e: unknown) => (e as RpcError).data?.code;

async function board() {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const agent = second(s.daemon, s.net, { client: ARCH, role: 'agent', name: ARCH });
  await agent.start();
  let n = 0;
  const id = () => `r${n++}`;
  const open = async (more: Record<string, unknown>, by = agent) =>
    (await by.call('task.new', { owner: ARCH, title: 't', body: 'b', request_id: id(), ...more })).task;
  const story = await open({}, s.client);
  const done = (task: number, by = agent) => by.call('task.done', { task, evidence: 'did it', request_id: id() });
  const edit = (more: Record<string, unknown> & { task: number }) => agent.call('task.edit', { ...more, request_id: id() });
  const get = (task: number) => s.client.call('task.get', { task });
  const close = () => {
    agent.close();
    s.client.close();
  };
  return { s, agent, open, story, done, edit, get, close };
}

test('work for a request opens under its story without holding it, and a named parent does hold it', async () => {
  const b = await board();
  const placed = await b.open({ request: b.story });
  let t = await b.get(b.story);
  assert.deepEqual([t.request, t.children, t.blocked_by], [b.story, [placed], []]);
  assert.deepEqual([(await b.get(placed)).parent, (await b.get(placed)).request], [b.story, b.story]);
  const held = await b.open({ parent: b.story });
  t = await b.get(b.story);
  assert.deepEqual(t.blocked_by, [held]);
  assert.equal(code(await b.done(b.story).catch((e) => e)), 'refused');
  b.close();
});

test('a done with given work open ends the own part, and the story returns after that work', async () => {
  const b = await board();
  const work = await b.open({ request: b.story });
  const draft = await b.open({ request: b.story, draft: true });
  const waiter = await b.open({ request: b.story, blocked_by: b.story });
  assert.equal(code(await b.done(b.story, b.s.client).catch((e) => e)), 'refused');
  await b.done(b.story);
  let t = await b.get(b.story);
  assert.deepEqual([t.state, t.evidence, t.blocked_by], ['queued', null, [work, waiter]]);
  assert.deepEqual((await b.get(waiter)).blocked_by, []);
  assert.equal(code(await b.open({ request: b.story, blocked_by: b.story }).catch((e) => e)), 'refused');
  await b.done(work);
  await b.done(waiter);
  assert.deepEqual((await b.get(b.story)).blocked_by, []);
  await b.done(b.story);
  assert.equal((await b.get(b.story)).state, 'done');
  // a draft holds nothing; queued, it opens the story again
  await b.agent.call('task.queue', { tasks: [draft], request_id: 'q' });
  t = await b.get(b.story);
  assert.deepEqual([t.state, t.blocked_by], ['queued', [draft]]);
  await b.agent.call('task.discard', { task: draft, reason: 'no', request_id: 'x' });
  assert.deepEqual((await b.get(b.story)).blocked_by, []);
  b.close();
});

test('a reopened child opens a done story, and a discarded story takes no work', async () => {
  const b = await board();
  const work = await b.open({ request: b.story });
  await b.done(work);
  await b.done(b.story);
  await b.agent.call('task.reopen', { task: work, request_id: 'o' });
  assert.deepEqual((await b.get(b.story)).blocked_by, [work]);
  await b.s.client.call('task.discard', { task: b.story, confirm_request_work: true, request_id: 'x' });
  assert.equal(code(await b.open({ request: b.story }).catch((e) => e)), 'refused');
  b.close();
});

test('a moved subtree takes the request of its new parent', async () => {
  const b = await board();
  const top = await b.open({ no_parent: true });
  const under = await b.open({ parent: top });
  assert.equal(code(await b.edit({ task: top, request: b.story }).catch((e) => e)), 'refused');
  await b.edit({ task: under, no_parent: true });
  await b.edit({ task: top, request: b.story });
  await b.edit({ task: under, parent: top });
  assert.equal((await b.get(under)).request, b.story);
  await b.done(b.story);
  assert.deepEqual((await b.get(b.story)).blocked_by, [top]);
  await b.edit({ task: top, no_parent: true });
  assert.deepEqual([(await b.get(under)).request, (await b.get(b.story)).blocked_by], [null, []]);
  b.close();
});

test('a request with no story keeps work beside it', async () => {
  const b = await board();
  b.s.daemon.tasks.seed({ id: 1800, from: 'founder', to: ARCH, title: 'old', state: 'doing', request: 1800, my_request: true });
  const beside = await b.open({ request: 1800 });
  assert.deepEqual([(await b.get(beside)).parent, (await b.get(beside)).request], [null, 1800]);
  b.close();
});

test('a finished story stops waiting on work moved out from deeper down', async () => {
  const b = await board();
  const middle = await b.open({ request: b.story, draft: true });
  const deep = await b.open({ parent: middle });
  await b.done(b.story);
  assert.deepEqual((await b.get(b.story)).blocked_by, [deep]);
  await b.edit({ task: deep, no_parent: true });
  assert.deepEqual((await b.get(b.story)).blocked_by, []);
  b.close();
});

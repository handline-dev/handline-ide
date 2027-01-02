import assert from 'node:assert/strict';
import { test } from 'node:test';
import { AGENTS } from '#src/fixtures.ts';
import { second, setup } from '#src/helpers.ts';
import { workspaceKey } from '#src/names.ts';
import { newSession } from '#src/session.ts';

test('marks only ended requests in the chosen workspace, then all, leaving a later end unread', async (t) => {
  const { daemon, client } = setup();
  t.after(() => client.close());
  for (const name of ['demo.writer', 'other.writer']) {
    const fx = { ...AGENTS[0], name };
    daemon.sessions.set(name, newSession(fx, new Date().toISOString()));
  }
  await client.start();
  const at = new Date().toISOString();
  for (const [id, to, state] of [
    [9701, 'demo.writer', 'done'],
    [9702, 'other.writer', 'done'],
    [9703, 'demo.writer', 'queued'],
  ] as const) {
    daemon.tasks.seed({
      id,
      from: 'human',
      to,
      title: `request ${id}`,
      request: id,
      my_request: true,
      requested_by: 'p1',
      state,
      ...(state === 'done' && { done: at }),
    });
    daemon.requests.add({ task: id, seen: false });
  }
  const ids = async () => new Set((await client.call('requests.view', {})).ended.map((row) => row.task));
  assert.ok((await ids()).has(9701) && (await ids()).has(9702));
  const marked = await client.call('requests.seen_all', { workspace: workspaceKey('demo'), request_id: 'one' });
  assert.deepEqual(marked.marked, [{ task: 9701, at }]);
  assert.ok(!(await ids()).has(9701) && (await ids()).has(9702));
  await client.call('requests.seen_all', { request_id: 'all' });
  assert.ok(!(await ids()).has(9702));
  daemon.tasks.seed({
    id: 9701,
    from: 'human',
    to: 'demo.writer',
    title: 'request 9701',
    request: 9701,
    my_request: true,
    requested_by: 'p1',
    state: 'done',
    done: new Date(Date.parse(at) + 1000).toISOString(),
  });
  assert.ok((await ids()).has(9701));
  await client.call('task.seen', { task: 9701, request_id: 'single' });
  assert.ok(!(await ids()).has(9701));
  daemon.tasks.seed({
    id: 9701,
    from: 'human',
    to: 'demo.writer',
    title: 'request 9701',
    request: 9701,
    my_request: true,
    requested_by: 'p1',
    state: 'done',
    done: new Date(Date.parse(at) + 2000).toISOString(),
  });
  assert.ok((await ids()).has(9701));
  daemon.tasks.seed({
    id: 9703,
    from: 'human',
    to: 'demo.writer',
    title: 'request 9703',
    request: 9703,
    my_request: true,
    requested_by: 'p1',
    state: 'done',
    done: at,
  });
  assert.ok((await ids()).has(9703));
});

test('marking one person’s ended requests does not mark another person’s', async (t) => {
  const { daemon, net, client: owner } = setup();
  const memberKey = daemon.people.add({ display_name: 'Mira', role: 'member' });
  const member = second(daemon, net, { role: 'member', person: memberKey });
  t.after(() => {
    owner.close();
    member.close();
  });
  await Promise.all([owner.start(), member.start()]);
  const at = new Date().toISOString();
  for (const [id, person] of [
    [9801, 'p1'],
    [9802, memberKey],
  ] as const) {
    daemon.tasks.seed({
      id,
      from: person,
      to: 'demo.writer',
      title: `request ${id}`,
      request: id,
      my_request: true,
      requested_by: person,
      state: 'done',
      done: at,
    });
    daemon.requests.add({ task: id, seen: false });
  }
  daemon.tasks.seed({
    id: 9803,
    from: 'demo.writer',
    to: 'demo.writer',
    title: 'agent work',
    request: 9803,
    my_request: true,
    requested_by: null,
    state: 'done',
    done: at,
  });
  daemon.requests.add({ task: 9803, seen: false });
  const ids = async (client: typeof owner) => new Set((await client.call('requests.view', {})).ended.map((row) => row.task));
  assert.ok((await ids(owner)).has(9801) && (await ids(member)).has(9802));
  assert.ok(!(await ids(owner)).has(9803) && !(await ids(member)).has(9803));
  await owner.call('requests.seen_all', { request_id: 'owner' });
  assert.ok(!(await ids(owner)).has(9801) && (await ids(member)).has(9802));
  await member.call('requests.seen_all', { request_id: 'member' });
  assert.ok(!(await ids(member)).has(9802));
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { AGENTS } from '#src/fixtures.ts';
import { setup } from '#src/helpers.ts';
import { task } from '#src/seedkit.ts';
import { newSession } from '#src/session.ts';

const AGENT = 'node.bob';

test("an agent's node is its session's, else its open task's, workspace's or last session's; none before it ran", async () => {
  const { daemon, client } = setup();
  const s = newSession({ ...AGENTS[0], name: AGENT, session: null, task: null }, daemon.iso());
  daemon.sessions.set(AGENT, s);
  await client.start();
  const node = async () => (await client.call('agents.list', {})).agents.find((a) => a.key === AGENT)?.node;
  assert.equal(await node(), null, 'never ran');

  task(daemon, 9001, { id: 9001, from: 'human', to: AGENT, title: 'work', state: 'doing', device: 'n-task' });
  s.fx = { ...s.fx, task: { id: 9001, title: 'work' } };
  daemon.script.startSession(s, { kind: 'daemon', name: 'daemon' }, { wake: false });
  assert.equal(await node(), 'n-task');
  daemon.tasks.place(9001, 'n-other');
  assert.equal(await node(), 'n-task', 'an open session stays where it opened');

  daemon.script.stopSession(s, 'close', { kind: 'daemon', name: 'daemon' });
  assert.equal(await node(), 'n-other');
  daemon.tasks.find(9001).state = 'done';
  assert.equal(await node(), 'n-task', 'the last session, on a workspace set to no machine');
  daemon.spaces.putOn('node', 'n-workspace');
  assert.equal(await node(), 'n-workspace');
  client.close();
});

test('a seeded open session stays where it was first seen', async () => {
  const { daemon, client } = setup();
  await client.start();
  const node = async () => (await client.call('agents.list', {})).agents.find((a) => a.key === 'handline.architect')?.node; // local-ref-ok: a fixture agent
  assert.equal(await node(), 'm-fake');
  daemon.spaces.putOn('handline', 'n-other');
  assert.equal(await node(), 'm-fake');
  client.close();
});

test('node status counts sessions on their actual device after a move', async () => {
  const { daemon, client } = setup();
  daemon.admin.lend({ id: 'd-test', name: 'Test', kind: 'mac' });
  const session = newSession({ ...AGENTS[0], name: AGENT, session: null, task: null }, daemon.iso());
  daemon.sessions.set(AGENT, session);
  await client.start();
  daemon.script.startSession(session, { kind: 'daemon', name: 'daemon' }, { wake: false });
  const nodes = async () => (await client.call('node.status', {})).nodes;
  assert.ok((await nodes()).find((node) => node.id === 'm-fake')!.agents?.keys?.includes(AGENT));
  daemon.script.stopSession(session, 'close', { kind: 'daemon', name: 'daemon' });
  daemon.spaces.putOn('node', 'n-d-test');
  daemon.script.startSession(session, { kind: 'daemon', name: 'daemon' }, { wake: false });
  const moved = await nodes();
  assert.ok(!moved.find((node) => node.id === 'm-fake')!.agents?.keys?.includes(AGENT));
  assert.ok(moved.find((node) => node.id === 'n-d-test')!.agents?.keys?.includes(AGENT));
  client.close();
});

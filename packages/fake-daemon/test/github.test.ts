import { test } from 'node:test';
import assert from 'node:assert/strict';
import { FakeGithub } from '#src/github.ts';
import { SELF_NODE } from '#src/usage.ts';

const ok = (said: string, extra?: object) => ({ accepted: true, said, ...extra });
const admin = { nodeName: (node: string) => (node === SELF_NODE ? 'Mac mini' : node) };
const by = { caller: 'p2', ok };

test('github.connect waits, then connects the caller and says people.changed at each move; a cancel ends a waiting login', async () => {
  const told: string[] = [];
  const g = new FakeGithub({ emit: (_t, type) => void told.push(type), admin });
  g.loginMs = 5;
  const started = g.call('github.connect', {}, by) as {
    login_id: string;
    device_code: string;
    action: { id: number; kind: string; state: string };
  };
  assert.ok(started.device_code);
  assert.deepEqual([started.action.kind, started.action.state], ['github', 'running']);
  assert.throws(() => g.call('github.connect', {}, by), { code: 'refused' });
  await new Promise((r) => setTimeout(r, 20));
  const { last_action: last, ...listed } = g.call('github.list', {}, by) as { last_action: { kind: string; state: string; said: string } };
  assert.deepEqual(listed, {
    connections: [
      {
        person: 'p2',
        login: 'octo-fake',
        name: 'Octo Fake',
        machine: SELF_NODE,
        machine_name: 'Mac mini',
        state: 'connected',
        reason: null,
      },
    ],
    login: { login_id: started.login_id, state: 'done', machine: SELF_NODE, account: 'octo-fake' },
  });
  assert.deepEqual([last.kind, last.state, last.said], ['github', 'done', 'GitHub is connected.']);
  g.loginMs = 10_000;
  const again = g.call('github.connect', {}, by) as { login_id: string };
  g.cancelConnection(again.login_id, by);
  assert.deepEqual((g.call('github.list', {}, by) as { login: unknown }).login, {
    login_id: again.login_id,
    state: 'cancelled',
    machine: SELF_NODE,
  });
  assert.deepEqual(told, ['people.changed', 'people.changed', 'people.changed', 'people.changed']);
});

test('cancelling a GitHub connection: an unknown login is not found, another person’s is refused, and an ended one of the caller’s is accepted', () => {
  const g = new FakeGithub({ emit: () => {}, admin });
  const connect = () => (g.call('github.connect', {}, by) as { login_id: string }).login_id;
  const cancel = (login_id: string, caller = 'p2') => g.cancelConnection(login_id, { caller, ok });
  const state = () => (g.call('github.list', {}, by) as { login: { state: string } }).login.state;
  assert.throws(() => cancel('gh-1'), { code: 'not_found', data: { code: 'not_found', what: 'login', name: 'gh-1' } });
  const first = connect();
  assert.throws(
    () => cancel(first, 'p3'),
    (e: { code: string; data: { gate: string } }) => e.code === 'refused' && e.data.gate === 'role',
  );
  assert.equal(state(), 'waiting');
  cancel(first);
  cancel(first);
  const second = connect();
  assert.deepEqual(cancel(first), ok('Cancelled.'));
  assert.equal(state(), 'waiting');
  cancel(second);
  assert.equal(state(), 'cancelled');
});

test('github.disconnect: forgets the caller’s connection on that machine alone, and refuses another person’s', () => {
  const g = new FakeGithub({ emit: () => {}, admin });
  const at = (person: string, machine: string) => ({ person, login: 'octo', name: '', machine });
  g.connections = [at('p2', 'm-1'), at('p2', 'm-2'), at('p3', 'm-3')];
  const disconnect = (machine: string) => g.call('github.disconnect', { login: 'octo', machine }, { caller: 'p2', ok });
  disconnect('m-1');
  assert.deepEqual(g.connections, [at('p2', 'm-2'), at('p3', 'm-3')]);
  assert.throws(() => disconnect('m-1'), { code: 'not_found' });
  assert.throws(() => disconnect('m-3'), { code: 'refused' });
});

test('github.list keeps the login row’s start between reads', async () => {
  const g = new FakeGithub({ emit: () => {}, admin });
  g.loginMs = 10_000;
  g.call('github.connect', {}, by);
  const read = () => (g.call('github.list', {}, by) as { last_action: { started_at: number; stage: string } }).last_action;
  const first = read();
  await new Promise((r) => setTimeout(r, 1100));
  assert.deepEqual([read().started_at, read().stage], [first.started_at, 'waiting']);
});

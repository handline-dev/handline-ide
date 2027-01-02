import { test } from 'node:test';
import assert from 'node:assert/strict';
import { second, setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

test('warning.dismiss takes a warning out of requests.view, a second time too, and one it does not have is not_found', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  s.daemon.tasks.warnings.push({
    task: null,
    title: 'Account gamma needs a login.',
    kind: 'warning',
    source: 'machine',
    id: 'login:gamma',
    agent: null,
    ask: null,
    warning: { kind: 'login', account: 'gamma' },
    items: [],
    unread: 0,
    first_unread: null,
    last_at: new Date().toISOString(),
  });
  const ids = async () => (await s.client.call('requests.view', {})).alerts.map((r) => r.id).filter((id) => id === 'login:gamma');
  assert.deepEqual(await ids(), ['login:gamma']);
  await s.client.call('warning.dismiss', { id: 'login:gamma', request_id: 'd1' });
  assert.deepEqual(await ids(), []);
  await s.client.call('warning.dismiss', { id: 'login:gamma', request_id: 'd2' });
  assert.deepEqual(await ids(), []);
  await assert.rejects(s.client.call('warning.dismiss', { id: 'login:omega', request_id: 'd3' }), /no warning/);
});

test('a dismissed warning is a decision in requests.view, kept once', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  s.daemon.tasks.warnings.push({
    task: null,
    title: 'About login:gamma',
    kind: 'warning',
    source: 'machine',
    id: 'login:gamma',
    agent: null,
    ask: null,
    warning: { kind: 'login', account: 'gamma' },
    items: [],
    unread: 0,
    first_unread: null,
    last_at: new Date().toISOString(),
  });
  await s.client.call('warning.dismiss', { id: 'login:gamma', request_id: 'd1' });
  await s.client.call('warning.dismiss', { id: 'login:gamma', request_id: 'd2' });
  const v = await s.client.call('requests.view', {});
  const answers = v.decided.filter((x) => x.kind === 'warning').map((x) => [x.warning!.id, x.warning!.answer]);
  assert.deepEqual(answers, [['login:gamma', 'dismissed']]);
});

test('a dismissed warning is a decision of the owner who dismissed it only', async (t) => {
  const { daemon, net, client: first } = setup({ client: 'boss' });
  const other = second(daemon, net, { role: 'owner', person: 'p3' });
  t.after(() => [first, other].forEach((c) => c.close()));
  await Promise.all([first.start(), other.start()]);
  daemon.tasks.warnings.push({
    task: null,
    title: 'About login:gamma',
    kind: 'warning',
    source: 'machine',
    id: 'login:gamma',
    agent: null,
    ask: null,
    warning: { kind: 'login', account: 'gamma' },
    items: [],
    unread: 0,
    first_unread: null,
    last_at: new Date().toISOString(),
  });
  await other.call('warning.dismiss', { id: 'login:gamma', request_id: 'd1' });
  const decided = async (c: typeof first) =>
    (await c.call('requests.view', {})).decided.filter((x) => x.kind === 'warning').map((x) => x.warning!.id);
  assert.deepEqual(await decided(other), ['login:gamma']);
  assert.deepEqual(await decided(first), []);
});

test('a row of macOS windows is an alert, not a turn, and warning.dismiss does not take it', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const before = (await s.client.call('requests.view', {})).counts;
  applySeeds(s.daemon, 'macos');
  const v = await s.client.call('requests.view', {});
  const ids = v.alerts.filter((r) => r.source === 'macos').map((r) => [r.id, r.need]);
  assert.deepEqual(ids.sort(), [
    ['1', 'alert'],
    ['2', 'alert'],
    ['3', 'alert'],
  ]);
  assert.deepEqual([v.turn.filter((r) => r.source === 'macos'), v.counts], [[], before]);
  await assert.rejects(s.client.call('warning.dismiss', { id: '1', request_id: 'd1' }), /no warning/);
});

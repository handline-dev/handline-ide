import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';

const ARCH = 'handline.architect'; // local-ref-ok

test('warning.dismiss takes a warning out of requests.pending, a second time too, and one it does not have is not_found', async () => {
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
  const ids = async () => (await s.client.call('requests.pending', {})).answer.map((r) => r.id).filter((id) => id === 'login:gamma');
  assert.deepEqual(await ids(), ['login:gamma']);
  await s.client.call('warning.dismiss', { id: 'login:gamma', request_id: 'd1' });
  assert.deepEqual(await ids(), []);
  await s.client.call('warning.dismiss', { id: 'login:gamma', request_id: 'd2' });
  assert.deepEqual(await ids(), []);
  await assert.rejects(s.client.call('warning.dismiss', { id: 'login:omega', request_id: 'd3' }), /no warning/);
});

test('an answered warning is a decision in requests.view: dismissed once, Not now or Yes to a step-down offer, and another level keeps none', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const warn = (id: string, warning: Record<string, unknown>) =>
    s.daemon.tasks.warnings.push({
      task: null,
      title: `About ${id}`,
      kind: 'warning',
      source: 'machine',
      id,
      agent: null,
      ask: null,
      warning: warning as never,
      items: [],
      unread: 0,
      first_unread: null,
      last_at: new Date().toISOString(),
    });
  const offer = (work: string) => ({ kind: 'review', agent: ARCH, work, line: 'Ten OK.', level: 'one_in_two' });
  warn('login:gamma', { kind: 'login', account: 'gamma' });
  warn(`review:${ARCH}:screen`, offer('screen'));
  warn(`review:${ARCH}:docs`, offer('docs'));
  warn(`review:${ARCH}:daemon`, offer('daemon'));
  const looked = s.daemon.tasks.all()[0];
  s.daemon.tasks.reviews.set(
    ARCH,
    new Map([['screen', { level: 'every', record: [{ task: looked.id, ok_first: true, miss: null, at: '2026-12-01T00:00:00Z' }] }]]),
  );
  await s.client.call('warning.dismiss', { id: 'login:gamma', request_id: 'd1' });
  await s.client.call('warning.dismiss', { id: 'login:gamma', request_id: 'd2' });
  await s.client.call('setting.set', { agent: ARCH, key: 'review.screen', value: 'one_in_two', request_id: 'r1' });
  await s.client.call('warning.dismiss', { id: `review:${ARCH}:docs`, request_id: 'd3' });
  await s.client.call('setting.set', { agent: ARCH, key: 'review.daemon', value: 'never', request_id: 'r2' });
  const v = await s.client.call('requests.view', {});
  const answers = v.decided.filter((x) => x.kind === 'warning').map((x) => [x.warning!.id, x.warning!.answer]);
  assert.deepEqual(answers.sort(), [
    ['login:gamma', 'dismissed'],
    [`review:${ARCH}:docs`, 'not_now'],
    [`review:${ARCH}:screen`, 'yes'],
  ]);
  const yes = v.decided.find((x) => x.warning?.answer === 'yes')!.warning!;
  assert.deepEqual(yes.review, {
    agent: ARCH,
    work: 'screen',
    from: 'every',
    offered: 'one_in_two',
    line: 'Ten OK.',
    looks: [{ task: looked.id, title: looked.title, ok_first: true, at: '2026-12-01T00:00:00Z' }],
  });
  assert.equal(v.decided.find((x) => x.warning?.id === 'login:gamma')!.warning!.review, null);
});

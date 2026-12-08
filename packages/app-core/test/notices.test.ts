// The notice model: merging, how long a toast stays, the list and its unread count.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { MAX_LIST, NEWS_MS, Notices } from '#src/notices.ts';

function clock() {
  let t = 1_000_000;
  return { now: () => t, tick: (ms: number) => (t += ms) };
}

test('news goes after 6 s; a need and a failure stay until opened or closed; all live on in the list', () => {
  const c = clock();
  const n = new Notices(c.now);
  n.push({ level: 'ok', text: 'Applied' });
  n.push({ level: 'fail', text: 'Not applied: busy' });
  n.push({ level: 'need', text: 'a.b is blocked' });
  assert.equal(n.toasts().length, 3);
  c.tick(NEWS_MS - 1);
  assert.equal(n.toasts().length, 3);
  c.tick(2);
  assert.deepEqual(
    n.toasts().map((x) => x.text),
    ['a.b is blocked', 'Not applied: busy'],
  );
  c.tick(3_600_000);
  assert.equal(n.toasts().length, 2);
  assert.equal(n.list().length, 3);
});

test('the same notice within a minute is one line counted x2, and after a minute it is a new line', () => {
  const c = clock();
  const n = new Notices(c.now);
  n.push({ level: 'fail', text: 'start: busy' });
  c.tick(30_000);
  n.push({ level: 'fail', text: 'start: busy' });
  assert.equal(n.list().length, 1);
  assert.equal(n.list()[0].count, 2);
  c.tick(61_000);
  n.push({ level: 'fail', text: 'start: busy' });
  assert.equal(n.list().length, 2);
});

test('at most three toasts stack, the oldest dropped from the screen but not the list', () => {
  const n = new Notices(clock().now);
  for (const t of ['a', 'b', 'c', 'd']) n.push({ level: 'ok', text: t });
  assert.deepEqual(
    n.toasts().map((x) => x.text),
    ['d', 'c', 'b'],
  );
  assert.equal(n.list().length, 4);
});

test('the pointer or the keyboard focus stops the clock of a toast, which runs on with what was left once both are gone', () => {
  const c = clock();
  const n = new Notices(c.now);
  const a = n.push({ level: 'ok', text: 'x' });
  c.tick(4000);
  n.hold(a.id, 'pointer');
  n.hold(a.id, 'focus');
  c.tick(60_000);
  assert.equal(n.toasts().length, 1);
  n.release(a.id, 'pointer');
  c.tick(60_000);
  assert.equal(n.toasts().length, 1, 'focus still holds it');
  n.release(a.id, 'focus');
  c.tick(1900);
  assert.equal(n.toasts().length, 1);
  c.tick(200);
  assert.equal(n.toasts().length, 0);
});

test('while the window is hidden or not focused no news clock runs, and one that comes meanwhile waits too', () => {
  const c = clock();
  const n = new Notices(c.now);
  n.push({ level: 'ok', text: 'before' });
  c.tick(5000);
  n.setAway(true);
  n.push({ level: 'ok', text: 'while away' });
  c.tick(600_000);
  assert.equal(n.toasts().length, 2);
  n.setAway(false);
  c.tick(900);
  assert.equal(n.toasts().length, 2);
  c.tick(200);
  assert.deepEqual(
    n.toasts().map((x) => x.text),
    ['while away'],
  );
  c.tick(NEWS_MS);
  assert.equal(n.toasts().length, 0);
});

test('opening closes only that toast and reads that notice; closing leaves it unread; dismissing spares a need', () => {
  const n = new Notices(clock().now);
  const a = n.push({ level: 'need', text: 'a.b is blocked' });
  const b = n.push({ level: 'need', text: 'Account x is out' });
  const c = n.push({ level: 'ok', text: 'Applied' });
  const f = n.push({ level: 'fail', text: 'Not applied' });
  n.open(a.id);
  assert.deepEqual(
    n.toasts().map((x) => x.id),
    [f.id, c.id, b.id],
  );
  assert.equal(n.unread(), 3);
  n.close(b.id);
  assert.equal(n.unread(), 3, 'closed, still unread');
  assert.equal(n.list().length, 4);
  const d = n.push({ level: 'need', text: 'again' });
  n.dismissToasts();
  assert.deepEqual(
    n.toasts().map((x) => x.id),
    [d.id],
  );
});

test('the list keeps the last 100 and counts the unread until they are marked read', () => {
  const n = new Notices(clock().now);
  for (let i = 0; i < MAX_LIST + 5; i++) n.push({ level: 'info', text: `n${i}` });
  assert.equal(n.list().length, MAX_LIST);
  assert.equal(n.unread(), MAX_LIST);
  n.markAllRead();
  assert.equal(n.unread(), 0);
  n.push({ level: 'info', text: 'new' });
  assert.equal(n.unread(), 1);
});

test('removing the read ones keeps the unread', () => {
  const n = new Notices(clock().now);
  n.push({ level: 'info', text: 'a' });
  n.markAllRead();
  n.push({ level: 'fail', text: 'b' });
  n.removeRead();
  assert.deepEqual(
    n.list().map((x) => x.text),
    ['b'],
  );
});

test('dismissing hides the toasts and keeps the list', () => {
  const n = new Notices(clock().now);
  n.push({ level: 'fail', text: 'x' });
  n.dismissToasts();
  assert.equal(n.latestFailure(), null);
  assert.equal(n.list().length, 1);
});

test('the listeners hear when a toast runs out, so a screen that draws on change takes it down', (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const c = clock();
  const n = new Notices(c.now);
  let heard = 0;
  n.subscribe(() => heard++);
  n.push({ level: 'ok', text: 'x' });
  const after = heard;
  c.tick(NEWS_MS + 1);
  t.mock.timers.tick(NEWS_MS + 2);
  assert.ok(heard > after);
  assert.equal(n.toasts().length, 0);
});

test('with more than three on screen, news gives way before what needs the person', () => {
  const n = new Notices(clock().now);
  n.push({ level: 'need', text: 'blocked' });
  for (const t of ['a', 'b', 'c']) n.push({ level: 'ok', text: t });
  assert.deepEqual(
    n.toasts().map((x) => x.text),
    ['c', 'b', 'blocked'],
  );
});

test('a kept notice changes in place: one row, its toast back on screen when shown, only in the list when not, gone when dropped', () => {
  const n = new Notices(clock().now);
  n.keep({
    key: 'update',
    level: 'info',
    text: 'Updating Handline…',
    live: { busy: true, step: 'Building (1 of 3)', fraction: 0.33 },
    show: true,
  });
  n.keep({
    key: 'update',
    level: 'info',
    text: 'Updating Handline…',
    live: { busy: true, step: 'Building (2 of 3)', fraction: 0.66 },
    show: true,
  });
  assert.equal(n.list().length, 1);
  assert.equal(n.list()[0].live?.step, 'Building (2 of 3)');
  const before = n.list()[0];
  n.keep({ key: 'update', level: 'info', text: 'Updating Handline…', live: { busy: true, step: 'Building (3 of 3)' }, show: true });
  assert.notEqual(n.list()[0], before); // a new object, so a toast on screen is drawn again
  assert.equal(n.list()[0].id, before.id);
  const ready = n.keep({
    key: 'update',
    level: 'need',
    text: 'Handline is ready to restart',
    live: { actions: [{ label: 'Restart now', run: () => undefined, primary: true }] },
    show: true,
  });
  assert.deepEqual(
    n.toasts().map((x) => x.id),
    [ready.id],
  );
  n.close(ready.id); // Later
  n.keep({ key: 'update', level: 'need', text: 'Handline is ready to restart', live: ready.live!, show: false });
  assert.equal(n.toasts().length, 0);
  assert.equal(n.list().length, 1);
  assert.equal(n.unread(), 1);
  n.keep({ key: 'update', level: 'need', text: 'Handline is ready to restart', live: ready.live!, show: true });
  assert.equal(n.toasts().length, 1);
  n.drop('update');
  assert.equal(n.list().length, 0);
  assert.equal(n.toasts().length, 0);
});

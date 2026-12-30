import { test } from 'node:test';
import assert from 'node:assert/strict';
import { GAP_MS, IDLE_MS, PageCast, type CastImage, type Frame } from '#src/web-cast.ts';

function image(px: { width: number; height: number }, bytes: string, resized: number[]): CastImage {
  return {
    isEmpty: () => bytes === '',
    getSize: () => px,
    resize: (o) => {
      resized.push(o.width);
      return image({ width: o.width, height: px.height }, bytes, resized);
    },
    toJPEG: () => Buffer.from(bytes),
  };
}

function setup() {
  const clock = { now: 0 };
  let timers: { at: number; f: () => void }[] = [];
  const sent: Frame[] = [];
  const resized: number[] = [];
  const page = { ended: 0, captures: 0, painted: () => {}, picture: 'a' };
  const cast = new PageCast(
    {
      isDestroyed: () => false,
      capturePage: async () => {
        page.captures++;
        return image({ width: 2000, height: 1000 }, page.picture, resized);
      },
      beginFrameSubscription: (_dirty, cb) => void (page.painted = () => cb(image({ width: 2000, height: 1000 }, page.picture, resized))),
      endFrameSubscription: () => void page.ended++,
    },
    {
      send: async (f) => void sent.push(f),
      scale: () => 2,
      now: () => clock.now,
      setTimeout: (f, ms) => {
        const t = { at: clock.now + ms, f };
        timers.push(t);
        return t;
      },
      clearTimeout: (t) => void (timers = timers.filter((x) => x !== t)),
    },
  );
  const settle = async () => {
    for (let i = 0; i < 5; i++) await new Promise((r) => setImmediate(r));
  };
  const advance = async (ms: number) => {
    const end = clock.now + ms;
    for (;;) {
      const due = timers.filter((t) => t.at <= end).sort((a, b) => a.at - b.at)[0];
      if (!due) break;
      timers = timers.filter((t) => t !== due);
      clock.now = due.at;
      due.f();
      await settle();
    }
    clock.now = end;
    await settle();
  };
  const pictures = () => sent.map((f) => Buffer.from(f.data, 'base64').toString());
  return { cast, page, sent, resized, settle, advance, pictures };
}

test('a watched page is pictured at once, then after it paints, at most once a gap, in its own units', async () => {
  const t = setup();
  t.cast.start();
  await t.settle();
  assert.deepEqual(
    t.sent.map((f) => [f.width, f.height]),
    [[1000, 500]],
  );
  assert.deepEqual(t.resized, [1000], 'device pixels scaled down to the units input is given in');
  await t.advance(GAP_MS);
  t.page.picture = 'b';
  t.page.painted();
  await t.settle();
  t.page.picture = 'c';
  t.page.painted();
  t.page.picture = 'd';
  t.page.painted();
  await t.settle();
  assert.deepEqual(t.pictures(), ['a', 'b'], 'paints within a gap wait for it');
  await t.advance(GAP_MS);
  assert.deepEqual(t.pictures(), ['a', 'b', 'd'], 'and the last one is sent once after it');
  await t.advance(IDLE_MS * 2);
  assert.equal(t.page.captures, 1, "a paint's own picture is sent, not taken again, also once painting stops");
});

test('a page that paints nothing (its window hidden) is pictured once an idle time, and sent only when it changed', async () => {
  const t = setup();
  t.cast.start();
  await t.settle();
  await t.advance(IDLE_MS - 1);
  assert.equal(t.page.captures, 1);
  await t.advance(1);
  assert.deepEqual([t.page.captures, t.pictures()], [2, ['a']]);
  t.page.picture = 'b';
  await t.advance(IDLE_MS);
  assert.deepEqual([t.page.captures, t.pictures()], [3, ['a', 'b']]);
  t.cast.refresh();
  await t.advance(GAP_MS);
  assert.deepEqual(t.pictures(), ['a', 'b', 'b'], 'a new watcher is sent the picture again');
});

test('a stopped cast takes and sends nothing more and ends the page frame events', async () => {
  const t = setup();
  t.cast.start();
  await t.settle();
  t.page.picture = 'b';
  t.page.painted();
  t.cast.stop();
  await t.advance(IDLE_MS * 3);
  t.page.painted();
  await t.advance(IDLE_MS * 3);
  assert.deepEqual([t.page.captures, t.sent.length, t.page.ended], [1, 1, 1]);
});

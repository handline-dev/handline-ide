import { test } from 'node:test';
import assert from 'node:assert/strict';
import { PaintTabs, type PaintPage } from '#src/web-paint/tabs.ts';

type Sent = { to: number; frame: string; tab: string };

/** Textures named in order; `released` lists each release, so a double release or a leak shows. */
function setup() {
  const released: string[] = [];
  const sent: Sent[] = [];
  const waiting: { ok: () => void; fail: () => void }[] = [];
  const texture = (name: string) => ({ name, release: () => released.push(name) });
  const tabs = new PaintTabs<{ id: number }>({
    import: (t) => texture(`${(t as unknown as { name: string }).name}*`),
    send: (to, frame, tab) => {
      sent.push({ to: to.id, frame: (frame as unknown as { name: string }).name, tab });
      return new Promise((ok, fail) => waiting.push({ ok, fail: () => fail(new Error('gone')) }));
    },
  });
  const calls: string[] = [];
  const page: PaintPage = {
    isDestroyed: () => false,
    startPainting: () => calls.push('start'),
    stopPainting: () => calls.push('stop'),
    setSize: (w, h) => calls.push(`size ${w}x${h}`),
    close: () => calls.push('close'),
  };
  const settle = async (how: 'ok' | 'fail' = 'ok') => {
    waiting.shift()?.[how]();
    await new Promise((r) => setImmediate(r));
  };
  return { tabs, page, released, sent, calls, texture, settle };
}

const A = { id: 1 };
const B = { id: 2 };

test('a tab paints only while a page shows it, and a paint nobody shows is let go', () => {
  const t = setup();
  t.tabs.add('w', t.page);
  t.tabs.paint('w', t.texture('f1'));
  assert.deepEqual(t.released, ['f1']);
  assert.equal(t.tabs.show('w', A), true);
  t.tabs.hide('w');
  assert.deepEqual(t.calls, ['stop', 'start', 'stop']);
  assert.equal(t.tabs.show('nope', A), false);
});

test('one frame is on its way at a time; only the newest paint waits, and the last arrived frame is kept', async () => {
  const t = setup();
  t.tabs.add('w', t.page);
  t.tabs.show('w', A);
  t.tabs.paint('w', t.texture('f1'));
  t.tabs.paint('w', t.texture('f2'));
  t.tabs.paint('w', t.texture('f3'));
  assert.deepEqual(t.released, ['f2']); // overtaken while f1 was on its way
  await t.settle();
  assert.deepEqual(t.sent, [
    { to: 1, frame: 'f1*', tab: 'w' },
    { to: 1, frame: 'f3*', tab: 'w' },
  ]);
  await t.settle();
  assert.deepEqual(t.released, ['f2', 'f1*']); // f3 took f1's place as the last frame
});

test('a frame that did not arrive is let go and the last one stays', async () => {
  const t = setup();
  t.tabs.add('w', t.page);
  t.tabs.show('w', A);
  t.tabs.paint('w', t.texture('f1'));
  await t.settle();
  t.tabs.paint('w', t.texture('f2'));
  await t.settle('fail');
  assert.deepEqual(t.released, ['f2*']);
  t.tabs.show('w', B);
  assert.deepEqual(t.sent.at(-1), { to: 2, frame: 'f1*', tab: 'w' });
});

test('shown in another page, the tab sends its last frame there at once, also when it moved while a frame was on its way', async () => {
  const t = setup();
  t.tabs.add('w', t.page);
  t.tabs.show('w', A);
  t.tabs.paint('w', t.texture('f1'));
  await t.settle();
  t.tabs.show('w', B);
  assert.deepEqual(t.sent.at(-1), { to: 2, frame: 'f1*', tab: 'w' });
  await t.settle();
  t.tabs.paint('w', t.texture('f2'));
  t.tabs.show('w', A); // f2 is still on its way to B
  assert.equal(t.sent.length, 3);
  await t.settle();
  assert.deepEqual(t.sent.at(-1), { to: 1, frame: 'f2*', tab: 'w' });
  assert.deepEqual(t.released, ['f1*']);
  assert.equal(t.tabs.shower('w'), A);
});

test('hide from a page that no longer shows the tab changes nothing; a page that goes hides only its own tabs', () => {
  const t = setup();
  t.tabs.add('w', t.page);
  t.tabs.add('x', t.page);
  t.tabs.show('w', A);
  t.tabs.show('x', B);
  t.tabs.hide('w', B);
  assert.equal(t.tabs.shower('w'), A);
  t.tabs.gone(A);
  assert.equal(t.tabs.shower('w'), null);
  assert.equal(t.tabs.shower('x'), B);
  assert.deepEqual(t.tabs.shownIn(B), ['x']);
});

test('a closed tab closes its page and lets every texture go, the one on its way once it settles', async () => {
  const t = setup();
  t.tabs.add('w', t.page);
  t.tabs.show('w', A);
  t.tabs.paint('w', t.texture('f1'));
  await t.settle();
  t.tabs.paint('w', t.texture('f2'));
  t.tabs.paint('w', t.texture('f3'));
  t.tabs.close('w');
  assert.deepEqual(t.released, ['f3']);
  assert.equal(t.calls.at(-1), 'close');
  await t.settle();
  assert.deepEqual(t.released.sort(), ['f1*', 'f2*', 'f3']);
  assert.equal(t.sent.length, 2);
  assert.equal(t.tabs.page('w'), null);
  assert.equal(t.tabs.resize('w', 10, 10), false);
});

test('resize sizes the page', () => {
  const t = setup();
  t.tabs.add('w', t.page);
  assert.equal(t.tabs.resize('w', 300, 200), true);
  assert.equal(t.calls.at(-1), 'size 300x200');
});

test('shown again in the same page while a frame was on its way, the last frame goes once more; a texture that cannot be readied is let go', async () => {
  const t = setup();
  t.tabs.add('w', t.page);
  t.tabs.show('w', A);
  t.tabs.paint('w', t.texture('f1'));
  t.tabs.show('w', A);
  await t.settle();
  assert.deepEqual(t.sent.at(-1), { to: 1, frame: 'f1*', tab: 'w' });
  assert.equal(t.sent.length, 2);
  const broken = new PaintTabs<{ id: number }>({
    import: () => {
      throw new Error('no');
    },
    send: async () => undefined,
  });
  broken.add('w', t.page);
  broken.show('w', A);
  broken.paint('w', t.texture('bad'));
  assert.equal(t.released.at(-1), 'bad');
});

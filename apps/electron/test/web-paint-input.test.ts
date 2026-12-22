import { test } from 'node:test';
import assert from 'node:assert/strict';
import { makeApi } from '#src/api.ts';
import type { FrameAt } from '#src/web-paint/frames.ts';
import { inputOf, PageInput } from '#src/web-paint/input.ts';

function setup() {
  const log: unknown[] = [];
  let slow: (() => void) | null = null;
  const page = { takes: false, frame: null as FrameAt | null | undefined, typesApart: false, attached: true, zoom: 1 };
  const input = new PageInput({
    sendInputEvent: (e) => log.push(['event', e]),
    focus: () => log.push('focus'),
    debuggerAttached: () => page.attached,
    zoomFactor: () => page.zoom,
    command: (method, params, session) => {
      log.push(session ? [method, params, session] : [method, params]);
      if (method === 'Input.imeSetComposition') return new Promise<void>((r) => (slow = r));
      return Promise.resolve();
    },
    takes: async (send) => {
      send();
      return page.takes;
    },
    leftAlone: (act) => log.push(['act', act]),
    frameAt: async () => page.frame,
    typesApart: () => page.typesApart,
    typedApart: () => log.push('typed'),
  });
  return { input, log, page, release: () => slow?.() };
}

test('inputOf takes each kind exactly and refuses the rest', () => {
  const ok = [
    { type: 'mouseDown', x: 1, y: 2, button: 'left', clickCount: 1, modifiers: ['shift'] },
    { type: 'mouseWheel', x: 1, y: 2, deltaX: 0, deltaY: -3 },
    { type: 'keyDown', keyCode: 'Enter', modifiers: ['meta'] },
    { type: 'keyDown', keyCode: '[', modifiers: ['meta'], act: 'back' },
    { type: 'compose', text: '하', start: 1, end: 1 },
    { type: 'commit', text: '한' },
    { type: 'files', phase: 'drop', x: 1, y: 2, files: ['/tmp/a.png'] },
  ];
  for (const e of ok) assert.deepEqual(inputOf(e), e);
  assert.deepEqual(inputOf({ type: 'char', keyCode: 'a', globalX: 5, movementX: 1 }), { type: 'char', keyCode: 'a' });
  const bad = [
    null,
    { type: 'mouseDown', x: Infinity, y: 2 },
    { type: 'mouseDown', x: 1, y: 2, button: 'back' },
    { type: 'mouseDown', x: 1, y: 2, clickCount: 9 },
    { type: 'keyDown', keyCode: '' },
    { type: 'keyDown', keyCode: 'a', modifiers: ['hyper'] },
    { type: 'keyDown', keyCode: 'a', act: 'quit' },
    { type: 'keyUp', keyCode: '[', act: 'back' },
    { type: 'compose', text: 'a', start: 0.5, end: 1 },
    { type: 'files', phase: 'drop', x: 1, y: 2, files: ['relative.png'] },
    { type: 'files', phase: 'leave', x: 1, y: 2, files: [] },
    { type: 'touchStart', x: 1, y: 2 },
  ];
  for (const e of bad) assert.equal(inputOf(e), null, JSON.stringify(e));
});

test('a press goes by DevTools in CSS pixels to focus the offscreen page, and a move carries the buttons held', async () => {
  const t = setup();
  t.page.zoom = 2;
  await t.input.give({ type: 'mouseDown', x: 2, y: 4, button: 'left', clickCount: 1 });
  await t.input.give({ type: 'mouseMove', x: 3, y: 4, modifiers: ['shift'] });
  await t.input.give({ type: 'mouseUp', x: 3, y: 4, button: 'left', clickCount: 1 });
  await t.input.give({ type: 'mouseMove', x: 5, y: 6 });
  assert.deepEqual(t.log, [
    ['Input.dispatchMouseEvent', { type: 'mousePressed', x: 1, y: 2, button: 'left', buttons: 1, modifiers: 0, clickCount: 1 }],
    ['event', { type: 'mouseMove', x: 3, y: 4, modifiers: ['shift', 'leftButtonDown'] }],
    ['event', { type: 'mouseUp', x: 3, y: 4, button: 'left', clickCount: 1, modifiers: [] }],
    ['event', { type: 'mouseMove', x: 5, y: 6, modifiers: [] }],
  ]);
});

test('a press still reaches the page after its debugger detaches', async () => {
  const t = setup();
  t.page.attached = false;
  await t.input.give({ type: 'mouseDown', x: 2, y: 4, button: 'left', clickCount: 1 });
  assert.deepEqual(t.log, [['event', { type: 'mouseDown', x: 2, y: 4, button: 'left', clickCount: 1, modifiers: [] }]]);
});

test('a browser key goes to the page first, and its act is done only when the page left it alone', async () => {
  const t = setup();
  const key = { type: 'keyDown' as const, keyCode: '[', modifiers: ['meta' as const] };
  await t.input.give({ ...key, act: 'back' });
  assert.deepEqual(t.log, ['focus', ['event', key], ['act', 'back']]);
  t.log.length = 0;
  t.page.takes = true;
  await t.input.give({ ...key, act: 'back' });
  assert.deepEqual(t.log, ['focus', ['event', key]]);
});

test('a browser key held down repeats no faster than the page answers', async () => {
  const t = setup();
  const key = { type: 'keyDown' as const, keyCode: '-', modifiers: ['meta' as const], act: 'zoom-out' as const };
  const repeat = { ...key, modifiers: ['meta' as const, 'isAutoRepeat' as const] };
  const zooms = () => t.log.filter((l) => JSON.stringify(l) === '["act","zoom-out"]').length;
  await Promise.all([t.input.give(key), t.input.give(repeat), t.input.give(repeat)]);
  assert.equal(zooms(), 1);
  await t.input.give(repeat);
  assert.equal(zooms(), 2);
});

test('a composition goes by DevTools, and the key after it waits for it', async () => {
  const t = setup();
  const composed = t.input.give({ type: 'compose', text: '하', start: 1, end: 1 });
  const key = t.input.give({ type: 'char', keyCode: 'a' });
  await new Promise((r) => setImmediate(r));
  assert.equal(t.log.length, 1);
  t.release();
  await composed;
  await key;
  await t.input.give({ type: 'commit', text: '한' });
  assert.deepEqual(t.log, [
    ['Input.imeSetComposition', { text: '하', selectionStart: 1, selectionEnd: 1 }],
    ['event', { type: 'char', keyCode: 'a', modifiers: [] }],
    ['Input.insertText', { text: '한' }],
  ]);
});

test('a drag the page started goes back to it as drag events and ends with the drop', async () => {
  const t = setup();
  await t.input.start();
  await t.input.give({ type: 'mouseDown', x: 1, y: 1, button: 'left', clickCount: 1 });
  t.input.dragged({ items: [] });
  await t.input.give({ type: 'mouseMove', x: 5, y: 5 });
  await t.input.give({ type: 'mouseMove', x: 9, y: 9 });
  await t.input.give({ type: 'mouseUp', x: 9, y: 9, button: 'left', clickCount: 1 });
  await t.input.give({ type: 'mouseMove', x: 10, y: 10 });
  const data = { items: [] };
  assert.deepEqual(t.log.slice(0, 1), [['Input.setInterceptDrags', { enabled: true }]]);
  assert.deepEqual(t.log.slice(2), [
    ['Input.dispatchDragEvent', { type: 'dragEnter', x: 5, y: 5, data }],
    ['Input.dispatchDragEvent', { type: 'dragOver', x: 5, y: 5, data }],
    ['Input.dispatchDragEvent', { type: 'dragOver', x: 9, y: 9, data }],
    ['Input.dispatchDragEvent', { type: 'drop', x: 9, y: 9, data }],
    ['event', { type: 'mouseUp', x: 9, y: 9, button: 'left', clickCount: 1 }],
    ['event', { type: 'mouseMove', x: 10, y: 10, modifiers: [] }],
  ]);
});

test('files from Finder are dragged in as a copy', async () => {
  const t = setup();
  await t.input.give({ type: 'files', phase: 'cancel', x: 1, y: 2, files: ['/a'] });
  assert.deepEqual(t.log, [
    ['Input.dispatchDragEvent', { type: 'dragCancel', x: 1, y: 2, data: { items: [], files: ['/a'], dragOperationsMask: 1 } }],
  ]);
});

test('files dropped over a frame that runs apart are dropped in it', async () => {
  const t = setup();
  t.page.frame = FRAME;
  await t.input.give({ type: 'files', phase: 'drop', x: 20, y: 120, files: ['/a'] });
  const data = { items: [], files: ['/a'], dragOperationsMask: 1 };
  assert.deepEqual(t.log, [['Input.dispatchDragEvent', { type: 'drop', x: 10, y: 20, data }, 's']]);
});

test('a press ends a drag whose release never came, and a refused drop still lets the mouse go', async () => {
  const t = setup();
  t.input.dragged({});
  await t.input.give({ type: 'mouseDown', x: 1, y: 1, button: 'left', clickCount: 1 });
  await t.input.give({ type: 'mouseMove', x: 2, y: 2 });
  assert.deepEqual(t.log.at(-1), ['event', { type: 'mouseMove', x: 2, y: 2, modifiers: ['leftButtonDown'] }]);
  const failing = new PageInput({
    sendInputEvent: (e) => t.log.push(['event', e]),
    focus: () => {},
    debuggerAttached: () => true,
    zoomFactor: () => 1,
    command: (method) =>
      method === 'Input.dispatchDragEvent' && t.log.push(method) > 0 ? Promise.reject(new Error('no')) : Promise.resolve(),
    takes: async () => true,
    leftAlone: () => {},
    frameAt: async () => null,
    typesApart: () => false,
    typedApart: () => {},
  });
  failing.dragged({});
  await failing.give({ type: 'mouseUp', x: 3, y: 3, button: 'left', clickCount: 1 });
  assert.deepEqual(t.log.at(-1), ['event', { type: 'mouseUp', x: 3, y: 3, button: 'left', clickCount: 1 }]);
});

const FRAME: FrameAt = { session: 's', to: (p) => ({ x: p.x - 10, y: p.y - 100 }) };
const mouseIn = (type: string, [x, y]: [number, number], more = {}) => [
  'Input.dispatchMouseEvent',
  { type, x, y, modifiers: 0, buttons: 0, ...more },
  's',
];

test('the mouse over a frame that runs apart goes to its session, and a button held keeps it there', async () => {
  const t = setup();
  t.page.frame = FRAME;
  await t.input.give({ type: 'mouseMove', x: 20, y: 120, button: 'left' });
  await t.input.give({ type: 'mouseDown', x: 20, y: 120, button: 'left', clickCount: 1 });
  t.page.frame = null;
  await t.input.give({ type: 'mouseMove', x: 5, y: 50, modifiers: ['shift'] });
  await t.input.give({ type: 'mouseUp', x: 5, y: 50, button: 'left', clickCount: 1 });
  await t.input.give({ type: 'mouseWheel', x: 5, y: 50, deltaX: 0, deltaY: -30 });
  assert.deepEqual(t.log, [
    ['event', { type: 'mouseMove', x: 20, y: 120 }], // the page's own hover ends on the frame
    mouseIn('mouseMoved', [10, 20], { button: 'none' }),
    mouseIn('mousePressed', [10, 20], { button: 'left', buttons: 1, clickCount: 1 }),
    mouseIn('mouseMoved', [-5, -50], { button: 'left', buttons: 1, modifiers: 8 }),
    mouseIn('mouseReleased', [-5, -50], { button: 'left', clickCount: 1 }),
    mouseIn('mouseMoved', [-1, -1], { button: 'none' }),
    ['event', { type: 'mouseWheel', x: 5, y: 50, deltaX: 0, deltaY: -30, modifiers: [] }],
  ]);
});

test('a release the system took keeps the mouse in no frame, and a page that does not answer leaves it where it was', async () => {
  const t = setup();
  t.page.frame = FRAME;
  await t.input.give({ type: 'mouseDown', x: 20, y: 120, button: 'right', clickCount: 1 });
  t.input.released(); // its menu opened
  t.page.frame = undefined;
  await t.input.give({ type: 'mouseMove', x: 21, y: 121 });
  assert.deepEqual(t.log.at(-1), mouseIn('mouseMoved', [11, 21], { button: 'none' }));
  t.page.frame = null;
  await t.input.give({ type: 'mouseMove', x: 5, y: 50 });
  assert.deepEqual(t.log.at(-1), ['event', { type: 'mouseMove', x: 5, y: 50, modifiers: [] }]);
});

test('a drag begun in a frame that runs apart is dropped in it, and its button let go there', async () => {
  const t = setup();
  t.page.frame = FRAME;
  await t.input.give({ type: 'mouseDown', x: 20, y: 120, button: 'left', clickCount: 1 });
  t.input.dragged({});
  await t.input.give({ type: 'mouseUp', x: 30, y: 130, button: 'left', clickCount: 1 });
  const at = { x: 20, y: 30, data: {} };
  assert.deepEqual(t.log.slice(-3), [
    ['Input.dispatchDragEvent', { type: 'dragEnter', ...at }, 's'],
    ['Input.dispatchDragEvent', { type: 'drop', ...at }, 's'],
    mouseIn('mouseReleased', [20, 30], { button: 'left', clickCount: 1 }),
  ]);
});

test('keys go by DevTools while the focus is in a frame that runs apart, a browser key asked about first', async () => {
  const t = setup();
  t.page.typesApart = true;
  await t.input.give({ type: 'keyDown', keyCode: '[', modifiers: ['meta', 'isAutoRepeat'], act: 'back' });
  await t.input.give({ type: 'char', keyCode: '\r' });
  assert.deepEqual(t.log, [
    'focus',
    'typed',
    [
      'Input.dispatchKeyEvent',
      { type: 'rawKeyDown', modifiers: 4, key: '[', code: 'BracketLeft', windowsVirtualKeyCode: 219, autoRepeat: true },
    ],
    ['act', 'back'],
    ['Input.dispatchKeyEvent', { type: 'char', modifiers: 0, text: '\r' }],
  ]);
});

test('a move another came after before its turn is let go', async () => {
  const t = setup();
  const moves = [1, 2, 3].map((x) => t.input.give({ type: 'mouseMove', x, y: 0 }));
  await Promise.all(moves);
  assert.deepEqual(t.log, [['event', { type: 'mouseMove', x: 3, y: 0, modifiers: [] }]]);
});

test('the page`s files reach the shell as the paths of the files the person dragged, never a path the page names', () => {
  const sent: unknown[][] = [];
  const real = { name: 'a.png' };
  const api = makeApi(
    { invoke: async () => ({}), on: () => undefined, send: (...args) => sent.push(args) },
    { pathOf: (f) => (f === real ? '/home/user/a.png' : '') },
  );
  const made = { name: 'id_ed25519', path: '/home/user/.ssh/id_ed25519' };
  api.webPaintInput?.('w', { type: 'files', phase: 'drop', x: 1, y: 2, files: [real, made, '/etc/passwd' as never] });
  api.webPaintInput?.('w', { type: 'char', keyCode: 'a' });
  assert.deepEqual(sent, [
    ['handline:webPaintInput', 'w', { type: 'files', phase: 'drop', x: 1, y: 2, files: ['/home/user/a.png'] }],
    ['handline:webPaintInput', 'w', { type: 'char', keyCode: 'a' }],
  ]);
});

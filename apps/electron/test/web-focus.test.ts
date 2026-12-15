import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  actFocused,
  givingBack,
  handsFree,
  hostComposes,
  hostPointer,
  keepFocus,
  keepTyping,
  type FocusHost,
  type FocusPage,
} from '#src/web-focus.ts';

/** An app window and its web tabs: a press on a page or on the window moves the focus there, as Chromium does. */
function fakeWindow() {
  const s = { focus: 'window' as number | 'window' };
  const given: { type: string; back: boolean }[] = [];
  const keys = new Set<(e: { preventDefault(): void }, k: object) => void>();
  const host = {
    id: 1,
    isDestroyed: () => false,
    sendInputEvent(e: { type: string }) {
      if (e.type === 'mouseDown') s.focus = 'window';
      given.push({ type: e.type, back: givingBack() });
    },
    executeJavaScript: async (code: string) => void (s.focus = Number(/=== (?<id>\d+)/.exec(code)?.groups?.id)),
    on: (_ev: string, f: never) => keys.add(f),
    removeListener: (_ev: string, f: never) => keys.delete(f),
  } as unknown as FocusHost;
  const page = (id: number) => {
    const on = new Set<(e: unknown, i: { type: string }) => void>();
    const typed: unknown[] = [];
    const composes = { on: false };
    const p = {
      id,
      isDestroyed: () => false,
      hostWebContents: host,
      get focusedFrame() {
        return s.focus === id ? {} : null;
      },
      on: (_ev: string, f: never) => on.add(f),
      removeListener: (_ev: string, f: never) => on.delete(f),
      sendInputEvent: (e: unknown) => void typed.push(e),
      executeJavaScriptInIsolatedWorld: async () => composes.on,
    } as unknown as FocusPage;
    const press = async ({ fires = true } = {}) => {
      s.focus = id;
      if (fires) [...on].forEach((f) => f({}, { type: 'mouseDown' }));
      const during = s.focus;
      await new Promise((r) => setTimeout(r, 20));
      return during;
    };
    return { p, press, on, typed, composes };
  };
  return { s, given, keys, host, page };
}

test('a press leaves the focus in the window: back before the press returns, by a press told apart from the person’s', async () => {
  const w = fakeWindow();
  const a = w.page(7);
  const during = await keepFocus(
    a.p,
    () => [a.p],
    () => a.press(),
  );
  assert.equal(during, 'window');
  assert.deepEqual(w.given, [
    { type: 'mouseDown', back: true },
    { type: 'mouseUp', back: true },
  ]);
  assert.equal(givingBack(), false);
  assert.equal(a.on.size, 0);
});

test('a press that fires no event (a frame from another site) gives the focus back while it still runs', async () => {
  const w = fakeWindow();
  const a = w.page(7);
  let during: unknown;
  await keepFocus(
    a.p,
    () => [a.p],
    async () => {
      await a.press({ fires: false });
      during = w.s.focus;
    },
  );
  assert.equal(during, 'window');
});

test('a person in the page itself keeps the focus there, and a press that fails says so', async () => {
  const w = fakeWindow();
  const a = w.page(7);
  w.s.focus = 7;
  await keepFocus(
    a.p,
    () => [a.p],
    () => a.press(),
  );
  assert.deepEqual([w.s.focus, w.given], [7, []]);
  w.s.focus = 'window';
  await assert.rejects(
    keepFocus(
      a.p,
      () => [a.p],
      () => Promise.reject(new Error('no')),
    ),
    /no/,
  );
});

test('a person in another web tab gets the focus back there, and what they type on the way', async () => {
  const w = fakeWindow();
  const [a, b] = [w.page(7), w.page(8)];
  w.s.focus = 8;
  const given = keepFocus(
    a.p,
    () => [a.p, b.p],
    () => a.press(),
  );
  while (!w.keys.size) await new Promise((r) => setImmediate(r));
  let kept = false;
  assert.equal(givingBack(), true, 'a key on its way back is not the person using the window');
  for (const f of w.keys) f({ preventDefault: () => (kept = true) }, { type: 'keyDown', key: 'x' });
  await given;
  await new Promise((r) => setTimeout(r, 40));
  assert.deepEqual([w.s.focus, kept, w.keys.size, givingBack()], [8, true, 0, false]);
  assert.deepEqual(
    b.typed.map((e) => (e as { type: string; keyCode: string }).type + (e as { keyCode: string }).keyCode),
    ['keyDownx', 'charx'],
  );
});

test('a press that takes long gives the focus back once: the person may then press in the page themselves', async () => {
  const w = fakeWindow();
  const a = w.page(7);
  await keepFocus(
    a.p,
    () => [a.p],
    async () => {
      await a.press();
      await a.press();
    },
  );
  assert.deepEqual([w.s.focus, w.given.length], [7, 2]);
});

test('a press waits for a letter being composed, in the window or in another web tab, and for a button held', async () => {
  const w = fakeWindow();
  const [a, b] = [w.page(7), w.page(8)];
  const waits = async (start: () => void, end: () => void) => {
    start();
    let free = false;
    const waited = handsFree(a.p, () => [a.p, b.p]).then(() => (free = true));
    await new Promise((r) => setTimeout(r, 60));
    assert.equal(free, false);
    end();
    await waited;
  };
  await waits(
    () => hostComposes(w.host, { on: true }),
    () => hostComposes(w.host, { on: false }),
  );
  await waits(
    () => hostPointer(w.host, { type: 'mouseDown' }),
    () => hostPointer(w.host, { type: 'mouseUp' }),
  );
  await waits(
    () => hostPointer(w.host, { type: 'mouseMove', button: 'left' }),
    () => hostPointer(w.host, { type: 'mouseMove', modifiers: [] }),
  );
  w.s.focus = 8;
  await waits(
    () => (b.composes.on = true),
    () => (b.composes.on = false),
  );
});

test('a window that never answers does not keep the person’s keys', async () => {
  const w = fakeWindow();
  const [a, b] = [w.page(7), w.page(8)];
  w.s.focus = 8;
  w.host.executeJavaScript = () => new Promise(() => undefined);
  await keepFocus(
    a.p,
    () => [a.p, b.p],
    () => a.press(),
  );
  await new Promise((r) => setTimeout(r, 300));
  assert.deepEqual([w.keys.size, givingBack()], [0, false]);
});

test('a page acts focused until the last who drives it leaves', () => {
  const said: unknown[] = [];
  const sendCommand = async (_m: string, p?: object) => void said.push((p as { enabled: boolean }).enabled);
  const page = { isDestroyed: () => false, debugger: { sendCommand } };
  const ends = [actFocused(page, { held: () => true }), actFocused(page, { held: () => true })];
  ends.forEach((end) => end());
  assert.deepEqual(said, [true, true, false]);
});

/** The window as its preload has it: one field, and events sent by hand. */
function fakeDom() {
  const on = new Map<string, (e: unknown) => void>();
  const focused: string[] = [];
  const document = { activeElement: null as unknown };
  const focus = () => {
    focused.push('field');
    document.activeElement = field;
  };
  const field = { nodeType: 1, isConnected: true, focus };
  const win = { document, addEventListener: (t: string, f: never) => void on.set(t, f) } as unknown as Window;
  const told: boolean[] = [];
  keepTyping(win, (c) => told.push(c.on));
  const fire = (type: string, e: object) => {
    const felt = { prevented: false, stopped: false };
    const preventDefault = () => void (felt.prevented = true);
    const stopImmediatePropagation = () => void (felt.stopped = true);
    on.get(type)!({ type, preventDefault, stopImmediatePropagation, ...e });
    return felt;
  };
  const back = { clientX: 0, clientY: 0, altKey: true, metaKey: true, shiftKey: true };
  const blur = (relatedTarget: unknown = null) => {
    document.activeElement = null;
    fire('blur', { target: field, relatedTarget });
  };
  return { fire, back, blur, focused, told };
}

test('the window swallows the press that takes the focus back, and no other', () => {
  const { fire, back } = fakeDom();
  assert.deepEqual(fire('pointerdown', back), { prevented: false, stopped: true });
  assert.deepEqual(fire('mousedown', back), { prevented: true, stopped: true });
  assert.deepEqual(fire('mousedown', { ...back, shiftKey: false }), { prevented: false, stopped: false });
  assert.deepEqual(fire('mousedown', { ...back, clientX: 9 }), { prevented: false, stopped: false });
});

test('the field that lost the focus gets it back, whether it lost it before the press came or after; another blur is left', () => {
  const before = fakeDom();
  before.blur();
  assert.deepEqual(before.focused, [], 'the person’s own blur');
  before.fire('mousedown', before.back);
  assert.deepEqual(before.focused, ['field']);
  const after = fakeDom();
  after.fire('mousedown', after.back);
  after.blur();
  assert.deepEqual(after.focused, ['field']);
  after.blur({}); // to another field
  assert.deepEqual(after.focused, ['field']);
});

test('the window tells when a letter is being composed', () => {
  const { fire, told } = fakeDom();
  for (const t of ['compositionstart', 'compositionupdate', 'compositionend']) fire(t, {});
  assert.deepEqual(told, [true, true, false]);
});

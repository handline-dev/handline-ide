import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { WebPaintNotice } from '#src/web-paint/types.ts';
import type { WebPaintInput } from '#src/web-paint/input.ts';
import { PaintCalls, type PaintWindow, type TabCtl } from '#src/web-paint/calls.ts';
import { PaintTabs } from '#src/web-paint/tabs.ts';

const ORIGIN = 'http://127.0.0.1:4000';

function win(id: number) {
  const on = new Map<string, (() => void)[]>();
  const w: PaintWindow & { emit(ev: string): void } = {
    id,
    isDestroyed: () => false,
    on: (ev, f) => on.set(ev, [...(on.get(ev) ?? []), f]),
    emit: (ev) => on.get(ev)?.forEach((f) => f()),
  };
  return w;
}
const from = (sender: PaintWindow, url = `${ORIGIN}/`) => ({ sender, senderFrame: { url, parent: null } });

function setup() {
  const told: [number, WebPaintNotice][] = [];
  const made: { tab: string; o: object }[] = [];
  const given: [string, WebPaintInput][] = [];
  const did: string[] = [];
  const covered: number[] = [];
  const composed: number[] = [];
  const ctls: TabCtl[] = [];
  const tabs = new PaintTabs<PaintWindow>({ import: (t) => t, send: async () => undefined });
  const calls = new PaintCalls(ORIGIN, tabs, {
    partition: (p) => (p === undefined || p === 'persist:preview' ? 'persist:preview' : null),
    tell: (to, n) => told.push([to.id, n]),
    covered: (w) => covered.push(w.id),
    composed: (page) => composed.push(page.id),
    make: (tab, o) => {
      made.push({ tab, o: { ...o, from: o.from.id } });
      const ctl: TabCtl = {
        id: 100 + ctls.length,
        act: (a) => did.push(JSON.stringify(a)),
        page: {
          isDestroyed: () => false,
          startPainting: () => {},
          stopPainting: () => {},
          setSize: () => {},
          close: () => did.push('close'),
        },
        input: (e) => given.push([tab, e]),
        state: () => ({
          kind: 'state',
          tab,
          url: 'https://a.test/',
          title: 'A',
          canBack: false,
          canForward: false,
          loading: false,
          favicon: null,
        }),
        go: (to) => did.push(to),
        load: (url) => did.push(url),
      };
      ctls.push(ctl);
      return ctl;
    },
  });
  return { tabs, calls, told, made, given, did, covered, composed, ctls };
}

test('open makes the page once and shows it in the caller; an open of a tab that is there shows it, its page kept', () => {
  const t = setup();
  const a = win(1);
  const b = win(2);
  const open = { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 };
  assert.deepEqual(t.calls.act(from(a), open), { ok: true, id: 100 });
  assert.deepEqual(t.made, [{ tab: 'w', o: { url: 'https://a.test/', width: 400, height: 300, partition: 'persist:preview', from: 1 } }]);
  assert.deepEqual(t.calls.act(from(b), open), { ok: true, id: 100 });
  assert.equal(t.made.length, 1);
  assert.equal(t.tabs.shower('w'), b);
  assert.deepEqual(
    t.told.map(([to, n]) => [to, n.kind]),
    [
      [1, 'state'],
      [2, 'state'],
    ],
  );
});

test('only the app window is heard, with a tab, an http(s) address, sizes and a partition it may use', () => {
  const t = setup();
  const a = win(1);
  const open = { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 };
  const bad = (arg: object, f = from(a)) => assert.equal((t.calls.act(f, arg) as { ok: boolean }).ok, false, JSON.stringify(arg));
  bad(open, from(a, 'https://evil.test/'));
  bad({ ...open, tab: '' });
  bad({ ...open, tab: 'x'.repeat(129) });
  bad({ ...open, url: 'file:///etc/passwd' });
  bad({ ...open, width: 0 });
  bad({ ...open, height: 8193 });
  bad({ ...open, width: 1.5 });
  bad({ ...open, partition: 'persist:other' });
  bad({ act: 'show', tab: 'w' });
  assert.equal(t.made.length, 0);
  t.calls.act(from(a), open);
  bad({ act: 'go', tab: 'w', to: 'home' });
  bad({ act: 'load', tab: 'w', url: 'javascript:alert(1)' });
  bad({ act: 'size', tab: 'w', width: 10, height: -1 });
  bad({ act: 'fly', tab: 'w' });
  bad({ act: 'find', tab: 'w', text: '' });
  bad({ act: 'find', tab: 'w', text: 'x'.repeat(1025) });
  bad({ act: 'edit', tab: 'w', edit: 'delete' });
  bad({ act: 'zoom', tab: 'w', to: 'far' });
  bad({ act: 'choose', tab: 'w', index: -1 });
  bad({ act: 'choose', tab: 'w', index: 1.5 });
  bad({ act: 'box', tab: 'w', box: { x: 0, y: 0, width: 'wide', height: 1 } });
  bad({ act: 'box', tab: 'w', box: { x: Infinity, y: 0, width: 1, height: 1 } });
});

test("find, edit, zoom and a dropdown's choice reach the page, with only their own fields", () => {
  const t = setup();
  const a = win(1);
  t.calls.act(from(a), { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 });
  for (const act of [
    { act: 'find', tab: 'w', text: 'cat', forward: true, fresh: true, extra: 1 },
    { act: 'stopFind', tab: 'w' },
    { act: 'edit', tab: 'w', edit: 'paste' },
    { act: 'zoom', tab: 'w', to: 'reset' },
    { act: 'choose', tab: 'w', index: 2 },
    { act: 'choose', tab: 'w', index: null },
  ])
    assert.deepEqual(t.calls.act(from(a), act), { ok: true });
  assert.deepEqual(
    t.did.map((d) => JSON.parse(d) as object),
    [
      { act: 'find', text: 'cat', forward: true, fresh: true },
      { act: 'stopFind' },
      { act: 'edit', edit: 'paste' },
      { act: 'zoom', to: 'reset' },
      { act: 'choose', index: 2 },
      { act: 'choose', index: null },
    ],
  );
});

test("a press inside where a window draws a page, or a key while its keys go there, is that page's; anything else is the window's", () => {
  const t = setup();
  const a = win(1);
  const b = win(2);
  t.calls.act(from(a), { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 });
  const press = (x: number, y: number, to = a) => t.calls.pageOf(to, { type: 'mouseDown', x, y });
  const key = (to = a) => t.calls.pageOf(to, { type: 'keyDown' });
  assert.equal(press(20, 20), null);
  t.calls.act(from(a), { act: 'box', tab: 'w', box: { x: 10, y: 10, width: 100, height: 50 }, focused: false });
  assert.deepEqual([press(10, 10), press(109, 59), press(110, 30), press(50, 60), press(20, 20, b)], [100, 100, null, null, null]);
  assert.equal(key(), null);
  t.calls.act(from(a), { act: 'box', tab: 'w', box: { x: 10, y: 10, width: 100, height: 50 }, focused: true });
  assert.deepEqual([key(), key(b)], [100, null]);
  // another window's word on the tab moves nothing of this one's
  t.calls.act(from(b), { act: 'box', tab: 'w', box: null, focused: false });
  assert.deepEqual([press(20, 20), key()], [100, 100]);
  t.calls.act(from(a), { act: 'box', tab: 'w', box: null, focused: false });
  assert.deepEqual([press(20, 20), key()], [null, null]);
  t.calls.act(from(a), { act: 'box', tab: 'w', box: { x: 10, y: 10, width: 100, height: 50 }, focused: true });
  a.emit('did-navigate'); // a window loaded anew draws nothing until it says so
  assert.deepEqual([press(20, 20), key()], [null, null]);
  t.calls.act(from(a), { act: 'box', tab: 'w', box: { x: 10, y: 10, width: 100, height: 50 }, focused: true });
  t.calls.act(from(a), { act: 'close', tab: 'w' });
  assert.deepEqual([press(20, 20), key()], [null, null]);
});

test("a press on something over a page is said to be the window's own, by the app window alone", () => {
  const t = setup();
  const a = win(1);
  t.calls.act(from(a), { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 });
  assert.deepEqual(t.calls.act(from(a), { act: 'covered', tab: 'w' }), { ok: true });
  assert.equal((t.calls.act(from(a, 'https://a.test/'), { act: 'covered', tab: 'w' }) as { ok: boolean }).ok, false);
  assert.deepEqual(t.covered, [1]);
});

test('go, load, size and close reach the page; a closed tab is gone', () => {
  const t = setup();
  const a = win(1);
  t.calls.act(from(a), { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 });
  t.calls.act(from(a), { act: 'go', tab: 'w', to: 'back' });
  t.calls.act(from(a), { act: 'load', tab: 'w', url: 'https://b.test/' });
  assert.deepEqual(t.calls.act(from(a), { act: 'close', tab: 'w' }), { ok: true });
  assert.deepEqual(t.did, ['back', 'https://b.test/', 'close']);
  assert.equal(t.tabs.page('w'), null);
});

test('input reaches only the tab the calling window shows, and only a well-formed event', () => {
  const t = setup();
  const a = win(1);
  const b = win(2);
  t.calls.act(from(a), { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 });
  const click = { type: 'mouseDown', x: 1, y: 2, button: 'left', clickCount: 1 };
  t.calls.input(from(b), 'w', click);
  t.calls.input(from(a), 'w', { ...click, button: 'back' });
  t.calls.input(from(a), 'w', click);
  assert.deepEqual(t.given, [['w', click]]);
});

test('a letter being composed is told as the person’s; its commit, which also comes as they leave the page, is not', () => {
  const t = setup();
  const a = win(1);
  t.calls.act(from(a), { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 });
  t.calls.input(from(a), 'w', { type: 'commit', text: '한' });
  assert.deepEqual(t.composed, []);
  t.calls.input(from(a), 'w', { type: 'compose', text: '하', start: 1, end: 1 });
  assert.deepEqual(t.composed, [100]);
});

test('what a page says goes to its window, a tab hidden there included; a window that loads anew shows its tabs no more', () => {
  const t = setup();
  const a = win(1);
  const b = win(2);
  t.calls.act(from(a), { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 });
  t.calls.act(from(a), { act: 'hide', tab: 'w' });
  t.calls.said('w', { kind: 'cursor', tab: 'w', cursor: 'pointer' });
  assert.equal(t.calls.home('w'), a);
  t.calls.act(from(b), { act: 'show', tab: 'w' });
  t.calls.said('w', { kind: 'cursor', tab: 'w', cursor: 'text' });
  assert.deepEqual(
    t.told.map(([to, n]) => [to, n.kind]),
    [
      [1, 'state'],
      [1, 'cursor'],
      [2, 'state'],
      [2, 'cursor'],
    ],
  );
  b.emit('did-navigate');
  assert.equal(t.tabs.shower('w'), null);
  t.calls.act(from(b), { act: 'show', tab: 'w' });
  t.calls.ended('w', 'crashed', t.ctls[0]);
  assert.deepEqual(t.told.at(-1), [2, { kind: 'gone', tab: 'w', why: 'crashed' }]);
  assert.equal(t.tabs.page('w'), null);
  assert.equal(t.calls.home('w'), null);
});

test('a page that ended late says nothing of a new tab of the same name', () => {
  const t = setup();
  const a = win(1);
  const open = { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 };
  t.calls.act(from(a), open);
  t.calls.act(from(a), { act: 'close', tab: 'w' });
  t.calls.act(from(a), open);
  t.calls.ended('w', 'closed', t.ctls[0]);
  assert.equal(t.tabs.shower('w'), a);
  assert.equal(t.told.at(-1)?.[1].kind, 'state');
});

test('a window that closes closes the tabs it showed last; a tab another window took lives on', () => {
  const t = setup();
  const a = win(1);
  const b = win(2);
  const open = (tab: string) => ({ act: 'open', tab, url: 'https://a.test/', width: 400, height: 300 });
  t.calls.act(from(a), open('w'));
  t.calls.act(from(a), open('x'));
  t.calls.act(from(a), { act: 'hide', tab: 'x' });
  t.calls.act(from(a), open('y'));
  t.calls.act(from(b), { act: 'show', tab: 'y' });
  a.emit('destroyed');
  assert.equal(t.tabs.page('w'), null);
  assert.equal(t.tabs.page('x'), null);
  assert.equal(t.tabs.shower('y'), b);
});

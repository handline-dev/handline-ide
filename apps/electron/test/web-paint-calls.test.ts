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
  const ctls: TabCtl[] = [];
  const tabs = new PaintTabs<PaintWindow>({ import: (t) => t, send: async () => undefined });
  const calls = new PaintCalls(ORIGIN, tabs, {
    partition: (p) => (p === undefined || p === 'persist:preview' ? 'persist:preview' : null),
    tell: (to, n) => told.push([to.id, n]),
    make: (tab, o) => {
      made.push({ tab, o: { ...o, from: o.from.id } });
      const ctl: TabCtl = {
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
  return { tabs, calls, told, made, given, did, ctls };
}

test('open makes the page once and shows it in the caller; an open of a tab that is there shows it, its page kept', () => {
  const t = setup();
  const a = win(1);
  const b = win(2);
  const open = { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 };
  assert.deepEqual(t.calls.act(from(a), open), { ok: true });
  assert.deepEqual(t.made, [{ tab: 'w', o: { url: 'https://a.test/', width: 400, height: 300, partition: 'persist:preview', from: 1 } }]);
  assert.deepEqual(t.calls.act(from(b), open), { ok: true });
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

test('what a page says goes to the window that shows it; a window that loads anew or closes shows its tabs no more', () => {
  const t = setup();
  const a = win(1);
  t.calls.act(from(a), { act: 'open', tab: 'w', url: 'https://a.test/', width: 400, height: 300 });
  t.calls.said('w', { kind: 'cursor', tab: 'w', cursor: 'pointer' });
  a.emit('did-navigate');
  t.calls.said('w', { kind: 'cursor', tab: 'w', cursor: 'text' });
  assert.deepEqual(
    t.told.map(([, n]) => n.kind),
    ['state', 'cursor'],
  );
  assert.equal(t.tabs.shower('w'), null);
  t.calls.act(from(a), { act: 'show', tab: 'w' });
  t.calls.ended('w', 'crashed', t.ctls[0]);
  assert.deepEqual(t.told.at(-1), [1, { kind: 'gone', tab: 'w', why: 'crashed' }]);
  assert.equal(t.tabs.page('w'), null);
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

import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  ChromeFollower,
  followChrome,
  menuItems,
  reloadKey,
  type ChromeDeps,
  type ChromePage,
  type Item,
  type MenuParams,
} from '#src/web-chrome.ts';

const MAC = { mac: true };
const OFF_MAC = { mac: false };
const NO_EDIT = { canUndo: false, canRedo: false, canCut: false, canCopy: false, canPaste: false, canSelectAll: false };
const params = (p: Partial<MenuParams> = {}): MenuParams => ({
  x: 10,
  y: 20,
  linkURL: '',
  srcURL: '',
  mediaType: 'none',
  selectionText: '',
  isEditable: false,
  editFlags: NO_EDIT,
  ...p,
});

type Listener = (e: { preventDefault(): void }, arg: never) => void;
function setup(over: Partial<ChromeDeps> = {}) {
  const did: string[] = [];
  const on = new Map<string, Listener>();
  const s = { back: true, forward: false, destroyed: false, follows: 0 };
  const page = {
    id: 7,
    isDestroyed: () => s.destroyed,
    undo: () => void did.push('undo'),
    redo: () => void did.push('redo'),
    cut: () => void did.push('cut'),
    copy: () => void did.push('copy'),
    paste: () => void did.push('paste'),
    selectAll: () => void did.push('selectAll'),
    copyImageAt: (x: number, y: number) => void did.push(`copyImageAt ${x},${y}`),
    inspectElement: (x: number, y: number) => void did.push(`inspect ${x},${y}`),
    reload: () => void did.push('reload'),
    reloadIgnoringCache: () => void did.push('hard-reload'),
    navigationHistory: {
      canGoBack: () => s.back,
      canGoForward: () => s.forward,
      goBack: () => void did.push('back'),
      goForward: () => void did.push('forward'),
    },
    on: (ev: string, f: Listener) => {
      s.follows++;
      on.set(ev, f);
    },
    removeListener: (ev: string, f: Listener) => void (on.get(ev) === f && on.delete(ev)),
  } as unknown as ChromePage;
  const menus: Item[][] = [];
  const d: ChromeDeps = {
    acting: () => false,
    elsewhere: () => false,
    openTab: (tab, url) => void did.push(`open ${tab} ${url}`),
    popup: (_p, items) => void menus.push(items),
    openExternal: (url) => void did.push(`external ${url}`),
    copyText: (t) => void did.push(`copied ${t}`),
    mac: true,
    ...over,
  };
  const off = followChrome('tab1', page, d);
  const key = (input: Record<string, unknown>) => {
    let prevented = false;
    on.get('before-input-event')?.({ preventDefault: () => void (prevented = true) }, { type: 'keyDown', ...input } as never);
    return prevented;
  };
  const rightClick = (p: MenuParams) => on.get('context-menu')?.({ preventDefault: () => {} }, p as never);
  return { did, s, page, menus, off, on, key, rightClick };
}
const labels = (items: Item[]) => items.map((i) => (i === 'separator' ? '-' : i.label + (i.enabled === false ? ' (off)' : '')));

test('Cmd-R reloads the page, Shift-Cmd-R past the cache, and F5 too; the page keeps every other key', () => {
  const k = (input: Record<string, unknown>, mac = MAC) => reloadKey({ type: 'keyDown', ...input }, mac);
  assert.equal(k({ key: 'r', meta: true }), 'reload');
  assert.equal(k({ key: 'R', meta: true, shift: true }), 'hard-reload');
  assert.equal(k({ key: 'к', code: 'KeyR', meta: true }), 'reload'); // a layout whose R key types no Latin letter
  assert.equal(k({ key: 'p', code: 'KeyR', meta: true }), null); // Dvorak: that key is P
  assert.equal(k({ key: 'F5' }), 'reload');
  assert.equal(k({ key: 'F5', shift: true }), 'hard-reload');
  for (const input of [
    { key: 'f', meta: true },
    { key: 'l', meta: true },
    { key: '[', meta: true },
    { key: '=', meta: true },
    { key: 'r', meta: true, alt: true },
    { key: 'r', control: true },
    { key: 'F5', meta: true },
  ])
    assert.equal(k(input), null, JSON.stringify(input));
  assert.equal(reloadKey({ type: 'keyUp', key: 'r', meta: true }, MAC), null);
});

test('off the Mac the key is Ctrl-R', () => {
  assert.equal(reloadKey({ type: 'keyDown', key: 'r', control: true }, OFF_MAC), 'reload');
  assert.equal(reloadKey({ type: 'keyDown', key: 'r', meta: true }, OFF_MAC), null);
  assert.equal(reloadKey({ type: 'keyDown', key: 'F5', shift: true }, OFF_MAC), 'hard-reload');
});

test("a reload key reloads the page and goes no further; the page's own keys and an agent's input go on untouched", () => {
  const t = setup();
  assert.equal(t.key({ key: 'r', meta: true }), true);
  assert.equal(t.key({ key: 'r', meta: true, shift: true }), true);
  assert.equal(t.key({ key: 'f', meta: true }), false);
  assert.equal(t.key({ key: 'c', meta: true }), false);
  assert.deepEqual(t.did, ['reload', 'hard-reload']);
  const agent = setup({ acting: () => true });
  assert.equal(agent.key({ key: 'r', meta: true }), false);
  assert.deepEqual(agent.did, []);
});

test("the menu offers what is under the pointer: a link's, an image's, a field's or the selection's items, else the page's", () => {
  const t = setup();
  const items = (p: Partial<MenuParams>) => menuItems({ tab: 'tab1', page: t.page, p: params(p), d: dOf(t) });
  assert.deepEqual(labels(items({})), ['Back', 'Forward (off)', 'Reload', '-', 'Inspect Element']);
  assert.deepEqual(labels(items({ linkURL: 'https://example.com/a' })), [
    'Open Link in New Tab',
    'Open Link in Browser',
    'Copy Link Address',
    '-',
    'Inspect Element',
  ]);
  assert.deepEqual(labels(items({ linkURL: 'javascript:alert(1)' })), ['Back', 'Forward (off)', 'Reload', '-', 'Inspect Element']);
  assert.deepEqual(labels(items({ mediaType: 'image', srcURL: 'https://example.com/a.png' })), [
    'Copy Image',
    'Copy Image Address',
    '-',
    'Inspect Element',
  ]);
  assert.deepEqual(labels(items({ selectionText: 'hi', editFlags: { ...NO_EDIT, canCopy: true } })), ['Copy', '-', 'Inspect Element']);
  assert.deepEqual(labels(items({ isEditable: true, editFlags: { ...NO_EDIT, canPaste: true, canSelectAll: true } })), [
    'Undo (off)',
    'Redo (off)',
    '-',
    'Cut (off)',
    'Copy (off)',
    'Paste',
    'Select All',
    '-',
    'Inspect Element',
  ]);
});

/** The deps a setup's page was followed with, read back from what its items do. */
function dOf(t: ReturnType<typeof setup>): ChromeDeps {
  return {
    acting: () => false,
    elsewhere: () => false,
    openTab: (tab, url) => void t.did.push(`open ${tab} ${url}`),
    popup: () => {},
    openExternal: (url) => void t.did.push(`external ${url}`),
    copyText: (text) => void t.did.push(`copied ${text}`),
    mac: true,
  };
}

test('each item does what it says, at the spot clicked; a right-click while the input comes from elsewhere opens no menu', () => {
  const t = setup();
  t.rightClick(params({ linkURL: 'https://example.com/a', mediaType: 'image', srcURL: 'https://example.com/i.png' }));
  assert.equal(t.menus.length, 1);
  for (const i of t.menus[0]) if (i !== 'separator') i.run();
  assert.deepEqual(t.did, [
    'open tab1 https://example.com/a',
    'external https://example.com/a',
    'copied https://example.com/a',
    'copyImageAt 10,20',
    'copied https://example.com/i.png',
    'inspect 10,20',
  ]);
  const driven = setup({ elsewhere: () => true });
  driven.rightClick(params());
  assert.equal(driven.menus.length, 0);
});

test('following ends with its answer, and leaves a page already gone alone', () => {
  const t = setup();
  t.off();
  assert.equal(t.on.size, 0);
  const gone = setup();
  gone.s.destroyed = true;
  gone.off();
  assert.equal(gone.on.size, 2);
});

test('a tab is followed on the page it shows: a new page ends the old one, the same page is not followed twice, none ends it', () => {
  const a = setup();
  const b = setup();
  const f = new ChromeFollower(dOf(a));
  f.shown('tab1', a.page);
  f.shown('tab1', a.page);
  assert.equal(a.s.follows, 4, 'its setup and the follower each listen once for the menu and the keys');
  f.shown('tab1', b.page);
  assert.equal(a.on.size, 0, 'the old page is no longer followed');
  f.shown('tab1', null);
  assert.equal(b.on.size, 0);
});

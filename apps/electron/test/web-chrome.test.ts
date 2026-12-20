import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  ChromeFollower,
  appKeyOf,
  keyScript,
  followChrome,
  menuItems,
  reloadKey,
  windowAct,
  zoomed,
  type ChromeDeps,
  type ChromePage,
  type Item,
  type MenuParams,
  type Press,
} from '#src/web-chrome.ts';

const MAC = { mac: true };
const OFF_MAC = { mac: false };
const KEY = { byKey: true };
const CLICK = { byKey: false };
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
  const s = { back: true, forward: false, destroyed: false, follows: 0, zoom: 0 };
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
    getZoomLevel: () => s.zoom,
    setZoomLevel: (z: number) => void (s.zoom = z),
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
    bar: (tab, act) => void did.push(`bar ${tab} ${act}`),
    appKey: (p, input) => void did.push(`app-key ${p.id} ${input.type} ${input.key}`),
    mac: true,
    ...over,
  };
  const off = followChrome('tab1', page, d);
  const key = (input: Record<string, unknown>) => {
    let prevented = false;
    const event = { type: 'keyDown', ...input };
    on.get('before-input-event')?.({ preventDefault: () => void (prevented = true) }, event as never);
    return prevented;
  };
  const rightClick = (p: MenuParams) => on.get('context-menu')?.({ preventDefault: () => {} }, p as never);
  const press = (p: Press) => on.get('input-event')?.({ preventDefault: () => {} }, p as never);
  return { did, s, page, menus, off, on, key, rightClick, press };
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

test("the person's app keys in a tab's page go to the app page, never to the web page; the menu's own and an agent's stay", () => {
  const t = setup();
  for (const input of [
    { key: 'w', meta: true },
    { key: 'k', meta: true },
    { key: 'b', meta: true },
    { key: 'Tab', control: true },
    { key: '2', code: 'Digit2', meta: true },
  ])
    assert.equal(t.key(input), true, JSON.stringify(input));
  for (const input of [
    { key: 'w', meta: true, shift: true }, // Close Window: the menu's
    { key: '2', code: 'Digit2', meta: true, control: true }, // Town: the menu's
    { key: '4', code: 'Digit4', meta: true, control: true }, // Go to Requests: the menu's
    { key: ',', code: 'Comma', meta: true }, // Settings: the menu's
    { key: 'c', meta: true },
    { key: 'k' },
  ])
    assert.equal(t.key(input), false, JSON.stringify(input));
  assert.deepEqual(t.did, [
    'app-key 7 keyDown w',
    'app-key 7 keyDown k',
    'app-key 7 keyDown b',
    'app-key 7 keyDown Tab',
    'app-key 7 keyDown 2',
  ]);
  const agent = setup({ acting: () => true });
  assert.equal(agent.key({ key: 'w', meta: true }), false);
  assert.deepEqual(agent.did, []);
});

test("Cmd going down and up in a tab's page reaches the app page too, for its key hints, and the page still sees it", () => {
  const t = setup();
  assert.equal(t.key({ key: 'Meta', meta: true }), false);
  assert.equal(t.key({ type: 'keyUp', key: 'Meta' }), false);
  assert.equal(t.key({ key: 'Shift', shift: true }), false);
  assert.deepEqual(t.did, ['app-key 7 keyDown Meta', 'app-key 7 keyUp Meta']);
  assert.equal(appKeyOf({ type: 'keyDown', key: 'Control', control: true }, { mac: false }), 'mod');
  assert.equal(appKeyOf({ type: 'keyDown', key: 'Control', control: true }, { mac: true }), null);
  const agent = setup({ acting: () => true });
  agent.key({ key: 'Meta', meta: true });
  assert.deepEqual(agent.did, []);
});

test('off a Mac the app keys are the Ctrl ones the table gives there, and the menu keeps its own', () => {
  const k = (input: Record<string, unknown>) => appKeyOf({ type: 'keyDown', ...input }, { mac: false });
  for (const input of [
    { key: 'w', code: 'KeyW', control: true },
    { key: 'Tab', control: true },
    { key: '1', code: 'Digit1', control: true },
  ])
    assert.equal(k(input), 'chord', JSON.stringify(input));
  for (const input of [
    { key: 'k', code: 'KeyK', control: true }, // a terminal's kill-line there: Search has no key
    { key: '4', code: 'Digit4', control: true, alt: true }, // Go to Requests: the menu's
    { key: 'w', code: 'KeyW', meta: true },
  ])
    assert.equal(k(input), null, JSON.stringify(input));
});

test('a key goes to the app page as a key of its document, its text only ever a string in the script', () => {
  const script = keyScript({ type: 'keyUp', key: '"); alert(1); ("', code: 'KeyA', control: true });
  const sent: { type: string; init: Record<string, unknown> }[] = [];
  const run = new Function('document', 'KeyboardEvent', script);
  run(
    { body: { dispatchEvent: (e: { type: string; init: Record<string, unknown> }) => sent.push({ type: e.type, init: e.init }) } },
    class {
      type: string;
      init: Record<string, unknown>;
      constructor(type: string, init: Record<string, unknown>) {
        this.type = type;
        this.init = init;
      }
    },
  );
  assert.deepEqual(sent, [
    {
      type: 'keyup',
      init: {
        key: '"); alert(1); ("',
        code: 'KeyA',
        metaKey: false,
        ctrlKey: true,
        altKey: false,
        shiftKey: false,
        bubbles: true,
        cancelable: true,
      },
    },
  ]);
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
    bar: (tab, act) => void t.did.push(`bar ${tab} ${act}`),
    appKey: () => {},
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
  assert.equal(a.s.follows, 5, 'its setup listens once for the menu and the keys, the follower for those and the presses');
  f.shown('tab1', b.page);
  assert.equal(a.on.size, 0, 'the old page is no longer followed');
  f.shown('tab1', null);
  assert.equal(b.on.size, 0);
});

const keyDown = (key: string, code = '') => ({ type: 'rawKeyDown', key, code, modifiers: ['meta'] });
const WINDOW = { id: 1 };

test("a browser key the tab's page left alone acts on that tab: find and the address bar in its bar, back, forward, zoom", () => {
  const t = setup();
  const f = new ChromeFollower(dOf(t));
  f.shown('tab1', t.page);
  for (const k of ['f', 'l', '[', ']', '=', '-', '0']) t.press(keyDown(k));
  for (const act of ['find', 'address', 'back', 'forward'] as const) assert.equal(f.act(act, KEY), true);
  assert.deepEqual(t.did, ['bar tab1 find', 'bar tab1 address', 'back'], 'no forward: the page has no forward history');
  f.act('zoom-in', KEY);
  f.act('zoom-in', KEY);
  assert.equal(t.s.zoom, 1);
  f.act('zoom-out', KEY);
  assert.equal(t.s.zoom, 0.5);
  f.act('zoom-reset', KEY);
  assert.equal(t.s.zoom, 0);
  t.press(keyDown('ф', 'KeyA'));
  t.press(keyDown('а', 'KeyF')); // a layout whose F key types no Latin letter
  f.act('find', KEY);
  assert.equal(t.did.at(-1), 'bar tab1 find');
  f.shown('tab1', null);
  assert.equal(f.act('back', KEY), false, 'a page no tab shows now is no tab');
  assert.equal(t.on.has('input-event'), false, 'nor is it followed');
});

test("a key acts where it went down, not where later keys went; an agent's or a watch's key does nothing", () => {
  const t = setup();
  let agent = false;
  const f = new ChromeFollower({ ...dOf(t), acting: () => agent });
  f.shown('tab1', t.page);
  assert.equal(f.act('back', KEY), false, 'no key yet');
  t.press(keyDown('['));
  f.press(WINDOW, keyDown('a'), { agent: false }); // pressed in the window while the page had the key
  f.press(WINDOW, { type: 'rawKeyDown', key: '[' }, { agent: false }); // typed, with no Cmd: no menu key
  f.act('back', KEY);
  assert.deepEqual(t.did, ['back']);
  f.press(WINDOW, keyDown('['), { agent: false });
  assert.equal(f.act('back', KEY), false, "a key in the window is the window's");
  agent = true;
  t.press(keyDown('f'));
  agent = false; // the mark ends with the input call, before the page answers that it left the key alone
  assert.equal(f.act('find', KEY), true);
  assert.deepEqual(t.did, ['back']);
  t.press({ type: 'keyUp', key: 'f' });
  f.act('find', KEY);
  assert.deepEqual(t.did, ['back'], "a key-up is no one's new key");
  t.press(keyDown('f'));
  f.act('find', KEY);
  assert.deepEqual(t.did, ['back', 'bar tab1 find']);
});

test("a menu item clicked acts where the person last pressed, never on a page an agent's press reached or a tab an agent drives", () => {
  const t = setup();
  let agent = false;
  let elsewhere = false;
  const f = new ChromeFollower({ ...dOf(t), acting: () => agent, elsewhere: () => elsewhere });
  f.shown('tab1', t.page);
  assert.equal(f.act('back', CLICK), false, 'no press yet');
  t.press({ type: 'mouseDown' });
  f.act('back', CLICK);
  assert.deepEqual(t.did, ['back']);
  f.press(WINDOW, { type: 'mouseDown' }, { agent: false }); // a click in the window hides the tab, which keeps Electron's focus
  assert.equal(f.act('back', CLICK), false);
  agent = true;
  t.press({ type: 'mouseDown' });
  agent = false;
  assert.equal(f.act('back', CLICK), false, "an agent's click is not the person's focus");
  t.press({ type: 'mouseDown' });
  elsewhere = true;
  assert.equal(f.act('back', CLICK), true);
  t.press(keyDown('['));
  assert.equal(f.act('back', KEY), true);
  assert.deepEqual(t.did, ['back'], 'the tab an agent drives is not changed by the menu');
});

test('zoom steps as the menu roles did, and Actual Size goes back to none', () => {
  assert.equal(zoomed(0, 'zoom-in'), 0.5);
  assert.equal(zoomed(-1, 'zoom-out'), -1.5);
  assert.equal(zoomed(3, 'zoom-reset'), 0);
});

test('outside a tab, Back and Forward move the app window through its history and zoom is its own', () => {
  const did: string[] = [];
  const s = { back: true, forward: false, zoom: 0 };
  const win = {
    navigationHistory: {
      canGoBack: () => s.back,
      canGoForward: () => s.forward,
      goBack: () => did.push('back'),
      goForward: () => did.push('forward'),
    },
    getZoomLevel: () => s.zoom,
    setZoomLevel: (z: number) => void (s.zoom = z),
  };
  windowAct(win, 'back');
  windowAct(win, 'forward');
  windowAct(win, 'zoom-in');
  windowAct(win, 'find');
  assert.deepEqual(did, ['back']);
  assert.equal(s.zoom, 0.5);
});

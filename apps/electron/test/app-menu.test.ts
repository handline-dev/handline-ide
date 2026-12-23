import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { MenuItemConstructorOptions } from 'electron';
import { accelerator, appMenu, GO_ROUTES, modeSaid, webTabSaid, type AppMode, type MenuActions } from '#src/app-menu.ts';

const NONE: Omit<MenuActions, 'mac'> = {
  go: () => undefined,
  switchMode: () => undefined,
  closeTab: () => undefined,
  reopenTab: () => undefined,
  web: () => undefined,
  reloadWindow: () => undefined,
  licenses: () => undefined,
};

const labels = (m: MenuItemConstructorOptions[]) => m.map((i) => i.label);
const sub = (m: MenuItemConstructorOptions[], label: string) =>
  (m.find((i) => i.label === label)?.submenu ?? []) as MenuItemConstructorOptions[];

test('View has Toggle Developer Tools in a dev run only', () => {
  const view = (dev: boolean) => sub(appMenu({ mac: true, dev, ...NONE }), 'View').map((i) => i.role);
  assert.ok(view(true).includes('toggleDevTools'));
  assert.ok(!view(false).includes('toggleDevTools'));
});

test('on a Mac the menu bar leads with Handline, then Edit, View, Go and Window', () => {
  const m = appMenu({ mac: true, ...NONE });
  assert.deepEqual(labels(m), ['Handline', 'Edit', 'View', 'Go', 'Window']);
  const app = sub(m, 'Handline');
  assert.ok(app.some((i) => i.role === 'about'));
  assert.ok(app.some((i) => i.role === 'quit'));
  assert.ok(app.some((i) => i.label === 'Settings…' && i.accelerator === 'Cmd+,'));
});

test('the Handline menu opens the third-party notices', () => {
  let opened = 0;
  const app = sub(appMenu({ mac: true, ...NONE, licenses: () => void opened++ }), 'Handline');
  (app.find((i) => i.label === 'Open Source Licenses')?.click as () => void)();
  assert.equal(opened, 1);
});

test('Edit carries the roles that make the text shortcuts work', () => {
  const roles = sub(appMenu({ mac: true, ...NONE }), 'Edit').map((i) => i.role);
  for (const r of ['undo', 'redo', 'cut', 'copy', 'paste', 'selectAll']) assert.ok(roles.includes(r as never), r);
});

test("each Go entry opens its screen on the shortcut table's key, which leaves Cmd-1 to 9 to the tabs", () => {
  const seen: string[] = [];
  const go = sub(appMenu({ mac: true, ...NONE, go: (s) => seen.push(s) }), 'Go');
  const screens = go.slice(0, Object.keys(GO_ROUTES).length);
  assert.deepEqual(
    screens.map((i) => `${i.label} ${i.accelerator}`),
    ['Agents Ctrl+Cmd+3', 'Requests Ctrl+Cmd+4', 'Tasks Ctrl+Cmd+5', 'Usage Ctrl+Cmd+6'],
  );
  screens.forEach((i) => (i.click as () => void)());
  assert.deepEqual(seen, ['team', 'requests', 'tasks', 'stats']);
  const other = sub(appMenu({ mac: false, ...NONE }), 'Go').slice(0, 4);
  assert.deepEqual(
    other.map((i) => i.accelerator),
    ['Ctrl+Alt+3', 'Ctrl+Alt+4', 'Ctrl+Alt+5', 'Ctrl+Alt+6'],
  );
});

test('an accelerator is the first key the table gives on this keyboard, none where it gives none', () => {
  assert.equal(accelerator('app.reopen', { mac: true }), 'Cmd+Shift+T');
  assert.equal(accelerator('tab.prev', { mac: false }), 'Ctrl+Shift+Tab');
  assert.equal(accelerator('web.back', { mac: false }), 'Alt+Left');
  assert.equal(accelerator('town.zoomIn', { mac: true }), 'Plus');
  assert.equal(accelerator('app.palette', { mac: false }), undefined);
});

test('off a Mac Settings and Quit live in File', () => {
  const file = sub(appMenu({ mac: false, ...NONE }), 'File');
  assert.ok(file.some((i) => i.label === 'Settings…') && file.some((i) => i.role === 'quit'));
});

test('Cmd+W belongs to Close Tab, never to closing the window', () => {
  let closed = 0;
  const win = sub(appMenu({ mac: true, ...NONE, closeTab: () => closed++ }), 'Window');
  const tab = win.find((i) => i.label === 'Close Tab')!;
  assert.equal(tab.accelerator, 'Cmd+W');
  (tab.click as () => void)();
  assert.equal(closed, 1);
  const window = win.find((i) => i.role === 'close')!;
  assert.equal(window.accelerator, 'Cmd+Shift+W');
  const other = sub(appMenu({ mac: false, ...NONE }), 'Window').find((i) => i.role === 'close')!;
  assert.equal(other.accelerator, 'Alt+F4'); // never the role's default Ctrl+W
  assert.equal(other.registerAccelerator, false);
});

test("the browser keys are menu items, which a web tab's page reaches only with a key it left alone", () => {
  const did: string[] = [];
  const m = appMenu({ ...NONE, mac: true, web: (act, { byKey }) => void did.push(`${act} ${byKey ? 'key' : 'click'}`) });
  const BY_KEY = { triggeredByAccelerator: true };
  const all = ['Edit', 'View', 'Go'].flatMap((l) => sub(m, l));
  const keys = Object.fromEntries(all.filter((i) => i.label).map((i) => [i.label, i.accelerator]));
  assert.equal(keys['Find…'], 'Cmd+F');
  assert.equal(keys['Open Location…'], 'Cmd+L');
  assert.equal(keys['Back'], 'Cmd+[');
  assert.equal(keys['Forward'], 'Cmd+]');
  assert.equal(keys['Actual Size'], 'Cmd+0');
  assert.equal(keys['Zoom In'], 'Cmd+=');
  assert.equal(keys['Zoom Out'], 'Cmd+-');
  const run = (label: string, { triggeredByAccelerator }: { triggeredByAccelerator: boolean }) =>
    (all.find((i) => i.label === label)!.click as (i: unknown, w: unknown, e: { triggeredByAccelerator: boolean }) => void)(null, null, {
      triggeredByAccelerator,
    });
  for (const [label, act] of [
    ['Find…', 'find'],
    ['Open Location…', 'address'],
    ['Back', 'back'],
    ['Forward', 'forward'],
    ['Actual Size', 'zoom-reset'],
    ['Zoom In', 'zoom-in'],
    ['Zoom Out', 'zoom-out'],
  ]) {
    run(label, BY_KEY);
    assert.equal(did.pop(), `${act} key`);
  }
  run('Back', { triggeredByAccelerator: false });
  assert.equal(did.pop(), 'back click');
  const view = sub(m, 'View').map((i) => i.role);
  for (const r of ['resetZoom', 'zoomIn', 'zoomOut']) assert.ok(!view.includes(r as never), `${r} would zoom an agent's page too`);
});

test("Cmd+R is the web tab's Reload, never the window's; Find, Open Location and Reload are greyed out with no web tab", () => {
  const did: string[] = [];
  const items = (webTab: boolean) => {
    const m = appMenu({ ...NONE, mac: true, webTab, web: (act) => void did.push(act), reloadWindow: () => void did.push('window') });
    return ['Edit', 'View', 'Go'].flatMap((l) => sub(m, l));
  };
  for (const on of [true, false])
    assert.deepEqual(
      ['Find…', 'Open Location…', 'Reload'].map((l) => items(on).find((i) => i.label === l)?.enabled),
      [on, on, on],
    );
  const reload = items(true).find((i) => i.label === 'Reload')!;
  const whole = items(true).find((i) => i.label === 'Reload Window')!;
  assert.deepEqual([reload.accelerator, reload.role, whole.accelerator, whole.role], ['Cmd+R', undefined, undefined, undefined]);
  for (const i of [reload, whole]) (i.click as (i: unknown, w: unknown, e: object) => void)(null, null, {});
  assert.deepEqual(did, ['reload', 'window']);
});

test('the web tab with the keys reaches the menu only from the app window, as a tab or null', () => {
  const origin = 'http://127.0.0.1:1';
  const window = { senderFrame: { url: `${origin}/`, parent: null } };
  const got: (string | null)[] = [];
  const say = (e: typeof window, arg: unknown) => webTabSaid({ e, origin, arg, apply: (t) => got.push(t) }).ok;
  assert.deepEqual([say(window, 'tab1'), say(window, null), say(window, 1)], [true, true, false]);
  assert.equal(say({ senderFrame: { url: 'https://example.com/', parent: null } }, 'tab1'), false);
  assert.deepEqual(got, ['tab1', null]);
});

test('off a Mac Back and Forward are Alt-Left and Alt-Right', () => {
  const go = sub(appMenu({ ...NONE, mac: false }), 'Go');
  assert.equal(go.find((i) => i.label === 'Back')?.accelerator, 'Alt+Left');
  assert.equal(go.find((i) => i.label === 'Forward')?.accelerator, 'Alt+Right');
});

test("View leads with IDE and Town on Ctrl-Cmd-1 and 2, the page's mode checked, and none checked or enabled before the first pick", () => {
  const seen: AppMode[] = [];
  const view = (mode: AppMode | null) => sub(appMenu({ ...NONE, mac: true, mode, switchMode: (m) => seen.push(m) }), 'View').slice(0, 2);
  assert.deepEqual(
    view('town').map((i) => [i.label, i.type, i.accelerator, i.checked]),
    [
      ['IDE', 'checkbox', 'Ctrl+Cmd+1', false],
      ['Town', 'checkbox', 'Ctrl+Cmd+2', true],
    ],
  );
  assert.deepEqual(
    view(null).map((i) => [i.checked, i.enabled]),
    [
      [false, false],
      [false, false],
    ],
  );
  for (const i of view('ide')) (i.click as () => void)();
  assert.deepEqual(seen, ['ide', 'town']);
  const other = sub(appMenu({ ...NONE, mac: false }), 'View').slice(0, 2);
  assert.deepEqual(
    other.map((i) => i.accelerator),
    ['Ctrl+Alt+1', 'Ctrl+Alt+2'],
  );
});

test('the mode the page says reaches the menu only from the app window, and only as ide, town or null', () => {
  const origin = 'http://127.0.0.1:1';
  const window = { senderFrame: { url: `${origin}/`, parent: null } };
  const got: (AppMode | null)[] = [];
  const say = (e: typeof window, arg: unknown) => modeSaid({ e, origin, arg, apply: (m) => got.push(m) }).ok;
  assert.equal(say(window, 'town'), true);
  assert.equal(say(window, null), true);
  assert.equal(say(window, 'tow'), false);
  assert.equal(say(window, undefined), false);
  assert.equal(say({ senderFrame: { url: 'https://example.com/', parent: null } }, 'ide'), false);
  assert.deepEqual(got, ['town', null]);
});

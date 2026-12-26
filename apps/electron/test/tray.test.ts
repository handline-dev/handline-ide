import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DATA_TOO_NEW_REASON } from '#src/owner.ts';
import { statusLine, trayIcon, trayImageFile, trayMenu, type TrayActions, type TrayFollow, type TrayView } from '#src/tray.ts';

const calls: string[] = [];
const actions: TrayActions = {
  open: () => calls.push('open'),
  inbox: () => calls.push('inbox'),
  setOpenAtLogin: (on) => calls.push(`login ${on}`),
  quit: () => calls.push('quit'),
  copy: (t) => calls.push(`copy ${t}`),
};
type State = Parameters<typeof trayMenu>[0];
const view = (over: Partial<TrayView> = {}): TrayView => ({
  unread: 0,
  working: 3,
  openAtLogin: true,
  details: false,
  ...over,
});
const labels = (s: State, v = view(), a = actions) => trayMenu(s, a, v).map((i) => i.label ?? '-');
const upd = (phase: NonNullable<TrayView['update']>['phase']) => ({
  phase,
  restart: () => calls.push('update-restart'),
  retry: () => calls.push('update-retry'),
});
const follow = (over: Partial<TrayFollow> = {}): TrayFollow => ({
  sha: 'aaa1111ffff',
  state: 'current',
  next: null,
  reason: '',
  check: () => calls.push('check'),
  restart: () => calls.push('restart'),
  ...over,
});

test('the menu, top to bottom: status, Open, Open at login, Quit; no daemon controls', () => {
  assert.deepEqual(labels('running'), ['Handline · 3 agents working', '-', 'Open Handline', '-', 'Open at login', '-', 'Quit Handline']);
  const items = trayMenu('running', actions, view());
  assert.equal(items[0].enabled, false);
  for (const l of ['Open Handline', 'Quit Handline']) items.find((i) => i.label === l)!.click!();
  assert.deepEqual(calls.splice(0), ['open', 'quit']);
});

test('the status line: how many agents work, starting', () => {
  const v = (over: Partial<TrayView> = {}) => ({ working: 1, ...over });
  assert.equal(statusLine('running', v()), 'Handline · 1 agent working');
  assert.equal(statusLine('running', v({ working: null })), 'Handline');
  assert.equal(statusLine('starting', v()), 'Handline is starting…');
  assert.equal(statusLine('failed', v()), 'Handline failed to start');
  assert.equal(statusLine('failed', v({ reason: DATA_TOO_NEW_REASON })), 'Handline needs an update');
});

test('Open at login is a checkbox that turns the setting the other way', () => {
  const on = trayMenu('running', actions, view()).find((i) => i.label === 'Open at login')!;
  assert.equal(on.type, 'checkbox');
  assert.equal(on.checked, true);
  on.click!();
  trayMenu('running', actions, view({ openAtLogin: false })).find((i) => i.label === 'Open at login')!.click!();
  assert.deepEqual(calls.splice(0), ['login false', 'login true']);
});

test('trouble names itself first, with the "!" badge: a down daemon opens the app, a failed update tries again', () => {
  for (const [s, v, label, call] of [
    ['stopped', view(), 'Handline is stopped', 'open'],
    ['failed', view(), 'Handline failed to start', 'open'],
    ['failed', view({ update: upd('failed') }), 'Handline failed to start', 'open'],
    ['running', view({ update: upd('failed') }), 'Update failed · Try again', 'update-retry'],
  ] as const) {
    const items = trayMenu(s, actions, v);
    assert.equal(items[0].label, label);
    items[0].click!();
    assert.equal(calls.pop(), call);
    assert.equal(trayIcon(s, { ...v, unread: 5 }), 'trouble'); // trouble outranks the rest
  }
});

test('items waiting on the person add Your turn, which opens the Inbox, and a dot', () => {
  assert.ok(labels('running', view({ unread: 3 })).includes('Your turn · 3'));
  assert.ok(labels('running', view({ unread: 250 })).includes('Your turn · 99+'));
  trayMenu('running', actions, view({ unread: 3 })).find((i) => i.label === 'Your turn · 3')!.click!();
  assert.equal(calls.pop(), 'inbox');
  assert.equal(trayIcon('running', view({ unread: 3 })), 'turn');
});

test('a ready (or put-off) update is an up-arrow badge and Restart to update under Open, which restarts', () => {
  for (const phase of ['ready', 'later'] as const) {
    const v = view({ update: upd(phase) });
    assert.equal(trayIcon('running', v), 'update');
    assert.deepEqual(labels('running', v).slice(2, 4), ['Open Handline', 'Restart to update']);
    trayMenu('running', actions, v).find((i) => i.label === 'Restart to update')!.click!();
    assert.equal(calls.pop(), 'update-restart');
  }
  for (const phase of ['idle', 'preparing'] as const) {
    assert.equal(trayIcon('running', view({ update: upd(phase) })), 'plain');
    assert.ok(!labels('running', view({ update: upd(phase) })).includes('Restart to update'));
  }
});

test('Option adds the daemon’s address and build and the commit, which copy on a click; no mode words anywhere', () => {
  const v = view({ details: true, link: { address: '127.0.0.1:7443', version: 'abc1234' }, follow: follow() });
  const l = labels('running', v);
  assert.ok(l.includes('127.0.0.1:7443 · abc1234'));
  assert.ok(l.includes('Handline is on main aaa1111'));
  assert.ok(l.includes('Check for update'));
  const items = trayMenu('running', actions, v);
  items.find((i) => i.label === '127.0.0.1:7443 · abc1234')!.click!();
  items.find((i) => i.label?.startsWith('Handline is on main'))!.click!();
  assert.deepEqual(calls.splice(0), ['copy 127.0.0.1:7443', 'copy aaa1111ffff']);
  assert.ok(!l.some((x) => /mode|connect/i.test(x)));
  assert.ok(!labels('running', view({ follow: follow() })).includes('Check for update'));
});

test('the menu has no update channel: it is picked in Settings', () => {
  assert.equal(labels('running').includes('Update channel'), false);
});

test('every icon is a template image file, whatever the theme, so macOS tints it for the bar', () => {
  for (const icon of ['plain', 'turn', 'update', 'trouble'] as const) assert.match(trayImageFile(icon), /Template\.png$/);
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { SHORTCUTS, clashes, isShortcut, keyLabel } from '#src/shortcuts.ts';

const press = (key: string, o: Partial<{ code: string; meta: boolean; ctrl: boolean; alt: boolean; shift: boolean }> = {}) => ({
  key,
  code: o.code,
  metaKey: !!o.meta,
  ctrlKey: !!o.ctrl,
  altKey: !!o.alt,
  shiftKey: !!o.shift,
});

test('has no two keys that can be active together on the same press', () => {
  assert.deepEqual(clashes(), []);
});

test('finds a planted duplicate', () => {
  const planted = { ...SHORTCUTS, 'x.dup': { mac: ['Meta+K'], other: [], scope: 'app', label: 'Dup' } } as const;
  assert.ok(clashes(planted).some((c) => JSON.stringify(c) === JSON.stringify(['app.palette', 'x.dup', 'Meta+K'])));
});

test('lets window keys of different windows share a letter', () => {
  const table = {
    a: { mac: ['S'], other: ['S'], scope: 'window', window: 'task', label: 'A' },
    b: { mac: ['S'], other: ['S'], scope: 'window', window: 'town', label: 'B' },
  } as const;
  assert.deepEqual(clashes(table), []);
});

test('reads a letter by its place, so a Korean input still matches', () => {
  assert.equal(isShortcut('app.palette', press('ㅏ', { code: 'KeyK', meta: true }), { mac: true }), true);
  assert.equal(isShortcut('app.palette', press('k', { code: 'KeyK', meta: true, shift: true }), { mac: true }), false);
  assert.equal(isShortcut('app.palette', press('k', { code: 'KeyK', ctrl: true }), { mac: false }), false);
});

test('keeps the modes and the Go screens off the tab digits', () => {
  assert.equal(isShortcut('tab.1', press('1', { code: 'Digit1', meta: true }), { mac: true }), true);
  assert.equal(isShortcut('mode.ide', press('1', { code: 'Digit1', meta: true }), { mac: true }), false);
  assert.equal(isShortcut('mode.ide', press('1', { code: 'Digit1', meta: true, ctrl: true }), { mac: true }), true);
  assert.equal(isShortcut('go.agents', press('3', { code: 'Digit3', meta: true, ctrl: true }), { mac: true }), true);
});

test('takes a bare symbol with or without Shift, and refuses it under a chord', () => {
  assert.equal(isShortcut('town.zoomIn', press('+', { code: 'Equal', shift: true })), true);
  assert.equal(isShortcut('town.find', press('/', { code: 'Slash' })), true);
  assert.equal(isShortcut('town.find', press('/', { code: 'Slash', meta: true })), false);
  // A German - is where / is.
  assert.equal(isShortcut('town.zoomOut', press('-', { code: 'Slash' })), true);
  assert.equal(isShortcut('town.find', press('-', { code: 'Slash' })), false);
});

test('shows a key as signs on a Mac and words elsewhere', () => {
  assert.equal(keyLabel('Meta+Shift+T', { mac: true }), '⇧⌘T');
  assert.equal(keyLabel('Alt+Meta+1', { mac: true }), '⌥⌘1');
  assert.equal(keyLabel('Meta+Enter', { mac: true }), '⌘↩\uFE0E');
  assert.equal(keyLabel('Ctrl+Shift+T', { mac: false }), 'Ctrl+Shift+T');
  assert.equal(keyLabel('ArrowUp', { mac: true }), '↑');
});

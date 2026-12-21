import { test } from 'node:test';
import assert from 'node:assert/strict';
import { followSelects, SELECT_OPENED, selectOf } from '#src/web-paint/select.ts';

test("a dropdown's word is read by allowlist; anything malformed opens nothing", () => {
  const payload = {
    x: 10,
    y: 20,
    width: 120,
    height: 19,
    selected: 1,
    options: [
      { label: 'one', disabled: false, group: '' },
      { label: 'two', group: 'G', extra: 'x' },
      { label: { toString: 1 }, disabled: true },
    ],
    more: 'dropped',
  };
  assert.deepEqual(selectOf('t', payload), {
    kind: 'select',
    tab: 't',
    box: { x: 10, y: 20, width: 120, height: 19 },
    options: [
      { label: 'one', disabled: false, group: '' },
      { label: 'two', disabled: false, group: 'G' },
      { label: '', disabled: true, group: '' },
    ],
    selected: 1,
  });
  assert.equal(selectOf('t', 'not json'), null);
  assert.equal(selectOf('t', { x: 1 }), null);
  assert.equal(selectOf('t', null), null);
  const odd = selectOf('t', { x: 'a', y: Infinity, options: [], selected: 1.5 });
  assert.deepEqual([odd?.box, odd?.selected], [{ x: 0, y: 0, width: 0, height: 0 }, -1]);
  const many = selectOf('t', { options: Array.from({ length: 3000 }, () => ({ label: 'x'.repeat(900) })) });
  assert.deepEqual([many?.options.length, many?.options[0].label.length], [2000, 500]);
});

test("a dropdown is told only from the page's top frame, its box at the page's zoom", () => {
  const heard: Record<string, (e: { senderFrame: unknown }, said: unknown) => void> = {};
  const mainFrame = {};
  const told: unknown[] = [];
  const page = { mainFrame, ipc: { on: (channel: string, f: (typeof heard)[string]) => (heard[channel] = f) }, getZoomFactor: () => 2 };
  followSelects('t', page, (n) => told.push(n));
  const said = { x: 10, y: 20, width: 30, height: 4, selected: 0, options: [] };
  heard[SELECT_OPENED]({ senderFrame: {} }, said);
  heard[SELECT_OPENED]({ senderFrame: null }, said);
  heard[SELECT_OPENED]({ senderFrame: mainFrame }, 'odd');
  assert.deepEqual(told, []);
  heard[SELECT_OPENED]({ senderFrame: mainFrame }, said);
  assert.deepEqual(told, [{ kind: 'select', tab: 't', box: { x: 20, y: 40, width: 60, height: 8 }, options: [], selected: 0 }]);
});

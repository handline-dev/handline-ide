import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  followSelects,
  SELECT_CHOSEN,
  SELECT_OPENED,
  SELECT_PLACE,
  SELECT_PLACED,
  selectOf,
  type SelectFrame,
} from '#src/web-paint/select.ts';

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

type Heard = (e: { senderFrame: SelectFrame | null }, said: unknown) => void;

/** A frame, and what it was sent. */
function frame(parent: SelectFrame | null = null) {
  const sent: [string, unknown][] = [];
  const s = { gone: false };
  return { parent, sent, s, isDestroyed: () => s.gone, send: (channel: string, said: unknown) => void sent.push([channel, said]) };
}

function followed() {
  const heard: Record<string, Heard> = {};
  const told: unknown[] = [];
  const page = { ipc: { on: (channel: string, f: Heard) => (heard[channel] = f) }, getZoomFactor: () => 2 };
  const choose = followSelects('t', page, (n) => told.push(n));
  return { heard, told, choose };
}
const said = { x: 10, y: 20, width: 30, height: 4, selected: 0, options: [] };
const box = { x: 10, y: 20, width: 30, height: 4 };

test("a dropdown of the page is told at the page's zoom, and its choice goes back once", () => {
  const { heard, told, choose } = followed();
  const main = frame();
  heard[SELECT_OPENED]({ senderFrame: null }, said);
  heard[SELECT_OPENED]({ senderFrame: main }, 'odd');
  assert.deepEqual(told, []);
  heard[SELECT_OPENED]({ senderFrame: main }, said);
  assert.deepEqual(told, [{ kind: 'select', tab: 't', box: { x: 20, y: 40, width: 60, height: 8 }, options: [], selected: 0 }]);
  choose(3);
  choose(null);
  assert.deepEqual(main.sent, [[SELECT_CHOSEN, 3]]);
});

test('one in a frame is placed by each frame around it in turn, and only by those; its choice goes to its own frame', () => {
  const { heard, told, choose } = followed();
  const main = frame();
  const outer = frame(main);
  const inner = frame(outer);
  heard[SELECT_PLACED]({ senderFrame: main }, box);
  heard[SELECT_OPENED]({ senderFrame: inner }, said);
  assert.deepEqual(outer.sent, [[SELECT_PLACE, box]]);
  heard[SELECT_PLACED]({ senderFrame: main }, box);
  assert.deepEqual(told, []);
  heard[SELECT_PLACED]({ senderFrame: outer }, { ...box, x: 60 });
  assert.deepEqual(main.sent, [[SELECT_PLACE, { ...box, x: 60 }]]);
  heard[SELECT_PLACED]({ senderFrame: main }, { ...box, y: 'odd' });
  assert.deepEqual(told, [{ kind: 'select', tab: 't', box: { x: 20, y: 0, width: 60, height: 8 }, options: [], selected: 0 }]);
  choose(1);
  assert.deepEqual(inner.sent, [[SELECT_CHOSEN, 1]]);
});

test('a frame that is gone is sent no choice', () => {
  const { heard, choose } = followed();
  const inner = frame(null);
  heard[SELECT_OPENED]({ senderFrame: inner }, said);
  inner.s.gone = true;
  choose(1);
  assert.deepEqual(inner.sent, []);
});

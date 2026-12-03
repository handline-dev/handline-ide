import { test } from 'node:test';
import assert from 'node:assert/strict';
import { pickRange } from '#src/pick-range.ts';

const rows = ['a', 'b', 'c', 'd', 'e'];
const of =
  (...on: string[]) =>
  (k: string) =>
    on.includes(k);

test('a forward range from the last clicked row picks every row between', () => {
  assert.deepEqual(pickRange({ shown: rows, anchor: 'b', clicked: 'd', picked: of('b') }), { keys: ['b', 'c', 'd'], on: true });
});

test('a backward range runs in drawn order too', () => {
  assert.deepEqual(pickRange({ shown: rows, anchor: 'd', clicked: 'a', picked: of('d') }), { keys: ['a', 'b', 'c', 'd'], on: true });
});

test('a range from an unchecked row clears it', () => {
  assert.deepEqual(pickRange({ shown: rows, anchor: 'b', clicked: 'e', picked: of('c', 'd', 'e') }), {
    keys: ['b', 'c', 'd', 'e'],
    on: false,
  });
});

test('after a filter only the rows still shown are taken', () => {
  assert.deepEqual(pickRange({ shown: ['a', 'c', 'e'], anchor: 'a', clicked: 'e', picked: of('a') }), { keys: ['a', 'c', 'e'], on: true });
});

test('an anchor filtered out, or under a folded section, makes the click a plain toggle', () => {
  assert.deepEqual(pickRange({ shown: ['c', 'd', 'e'], anchor: 'a', clicked: 'e', picked: of('a') }), { keys: ['e'], on: true });
  assert.deepEqual(pickRange({ shown: ['c', 'd', 'e'], anchor: 'a', clicked: 'e', picked: of('a', 'e') }), { keys: ['e'], on: false });
});

test('a range across a section break takes the rows of both sections that are shown', () => {
  // Section one holds a, b; section two holds c, d; the list passes them as drawn.
  assert.deepEqual(pickRange({ shown: ['a', 'b', 'c', 'd'], anchor: 'b', clicked: 'c', picked: of('b') }), { keys: ['b', 'c'], on: true });
});

test('no anchor yet is a plain toggle', () => {
  assert.deepEqual(pickRange({ shown: rows, anchor: null, clicked: 'c', picked: of() }), { keys: ['c'], on: true });
});

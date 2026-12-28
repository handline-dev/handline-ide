import { expect, test } from 'vitest';
import { pinnedPlaces } from '#src/requests/pinnedPlaces.ts';

const ys = { progress: 0, turn: 240, done: 1240, end: 2240 };
const at = (scrolled: number, marks = ys) => pinnedPlaces({ scrolled, inset: 0, viewHeight: 600, head: 40, ys: marks });

test('In progress stays above Your turn while the rows of Your turn are read', () => {
  const p = at(500);
  expect(p.progress).toEqual({ y: 0, arrow: 'up' });
  expect(p.turn).toEqual({ y: 40, arrow: 'none' });
  expect(p.done).toEqual({ y: 560, arrow: 'down' });
  expect(p.covered).toEqual({ top: 80, bottom: 40 });
});

test('at rest on Your turn both headers count as covered, so the scroll bar starts below them', () => {
  expect(at(200).covered.top).toBe(80);
});

test('in Done all three stay, and none once Done has gone by', () => {
  expect(at(1500).covered.top).toBe(120);
  expect(at(1500).done).toEqual({ y: 80, arrow: 'none' });
  expect(at(2300).covered.top).toBe(0);
});

test('with nothing in progress Your turn is the first', () => {
  const p = at(500, { ...ys, progress: -1 });
  expect(p.turn.y).toBe(0);
  expect(p.covered.top).toBe(40);
});

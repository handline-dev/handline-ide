import { test } from 'node:test';
import assert from 'node:assert/strict';
import { addPin, DEFAULT_NAV, movePin, navOf, togglePin, inSavedOrder, splitPinned } from '#src/nav.ts';

test('missing prefs read as the defaults', () => {
  assert.deepEqual(navOf(undefined), DEFAULT_NAV);
  assert.deepEqual(navOf({ nav: { ...DEFAULT_NAV, layout: 'flat' } }).layout, 'flat');
});

test('pins toggle and move', () => {
  assert.deepEqual(togglePin(['a'], 'b'), ['a', 'b']);
  assert.deepEqual(togglePin(['a', 'b'], 'a'), ['b']);
  assert.deepEqual(movePin(['a', 'b', 'c'], 'c', 0), ['c', 'a', 'b']);
  assert.deepEqual(movePin(['a', 'b'], 'x', 0), ['a', 'b']);
  assert.deepEqual(addPin(['a'], 'b'), ['a', 'b']);
  assert.deepEqual(addPin(['a', 'b'], 'a'), ['a', 'b']);
});

test('agents list in the saved order first, then the rest by name', () => {
  const agents = ['ui', 'lead', 'api', 'zed'].map((key) => ({ key, name: key }));
  assert.deepEqual(
    inSavedOrder(agents, ['zed', 'ui']).map((a) => a.key),
    ['zed', 'ui', 'api', 'lead'],
  );
});

test('the pinned agents leave the list, in pin order', () => {
  const { pinned, rest } = splitPinned(
    ['a', 'b', 'c'].map((key) => ({ key })),
    ['c', 'a', 'gone'],
  );
  assert.deepEqual(pinned, [{ key: 'c' }, { key: 'a' }]);
  assert.deepEqual(rest, [{ key: 'b' }]);
});

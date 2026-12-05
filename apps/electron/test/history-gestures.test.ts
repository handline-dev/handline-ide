import assert from 'node:assert/strict';
import { test } from 'node:test';
import { gestureAct } from '#src/history-gestures.ts';

test('a swipe is Back or Forward; anything else is nothing', () => {
  assert.equal(gestureAct('left'), 'back');
  assert.equal(gestureAct('right'), 'forward');
  assert.equal(gestureAct('up'), null);
  assert.equal(gestureAct('browser-backward'), null);
});

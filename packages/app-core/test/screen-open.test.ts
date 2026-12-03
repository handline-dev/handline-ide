import { test } from 'node:test';
import assert from 'node:assert/strict';
import { screenToOpen } from '#src/screen-open.ts';

test('a source the agent opens beside its shown chat opens the screen; one open already is brought up', () => {
  assert.equal(screenToOpen([], ['browser'], { shown: true, open: false }), 'open');
  assert.equal(screenToOpen([], ['browser'], { shown: true, open: true }), 'show');
});

test('nothing opens for a chat not shown, a screen open before the chat, or one the person closed', () => {
  assert.equal(screenToOpen([], ['browser'], { shown: false, open: false }), null);
  assert.equal(screenToOpen(null, ['browser'], { shown: true, open: false }), null);
  assert.equal(screenToOpen(['browser'], ['browser'], { shown: true, open: false }), null);
  assert.equal(screenToOpen(['browser'], [], { shown: true, open: false }), null);
});

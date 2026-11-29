import { test } from 'node:test';
import assert from 'node:assert/strict';
import { screenToOpen } from '#src/screen-open.ts';

test('a source the agent opens beside its shown chat opens the screen; one open already is brought up', () => {
  assert.equal(screenToOpen([], ['browser'], true, false), 'open');
  assert.equal(screenToOpen([], ['browser'], true, true), 'show');
});

test('nothing opens for a chat not shown, a screen open before the chat, or one the person closed', () => {
  assert.equal(screenToOpen([], ['browser'], false, false), null);
  assert.equal(screenToOpen(null, ['browser'], true, false), null);
  assert.equal(screenToOpen(['browser'], ['browser'], true, false), null);
  assert.equal(screenToOpen(['browser'], [], true, false), null);
});

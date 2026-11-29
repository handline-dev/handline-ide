import { test } from 'node:test';
import assert from 'node:assert/strict';
import { tokenView } from '#src/token-view.ts';

const base = { needsToken: true, token: null, inShell: true, shellSaidNone: false };

test('in the desktop app a pairing failure is its reason, never the pairing form', () => {
  assert.equal(tokenView({ ...base, shellSaidNone: true }), 'failed');
});

test('in the desktop app a refused token waits while it pairs again', () => {
  assert.equal(tokenView(base), 'wait');
  assert.equal(tokenView({ ...base, token: 't' }), 'connect');
});

test('a browser with no desktop app still gets the pairing form', () => {
  assert.equal(tokenView({ ...base, inShell: false, shellSaidNone: true }), 'pair');
  assert.equal(tokenView({ ...base, inShell: false, needsToken: false }), 'connect');
});

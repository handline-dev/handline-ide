import assert from 'node:assert/strict';
import { test } from 'node:test';
import { clusterFailure, clusterMessages } from '#src/cluster-failure.ts';
import { deviceFailure, deviceTimeouts } from '#src/hl-device.ts';

const childError = new Error('Command failed: /app/bin/hl device join https://example.test/join/synthetic');

test('a killed or signalled Join has fixed copy even if stderr contains a refusal', () => {
  for (const termination of [{ killed: true }, { signal: 'SIGTERM' as const }, { code: 'ETIMEDOUT' }]) {
    assert.equal(
      deviceFailure('join', Object.assign(new Error(childError.message), termination), 'join refused: Sign in first'),
      'The main computer did not answer in time.',
    );
  }
});

test('device failures use a recognised refusal and never display the command or arbitrary stderr', () => {
  assert.equal(deviceFailure('join', childError, 'earlier output\njoin refused: Sign in first\r\n'), 'Sign in first');
  assert.equal(deviceFailure('join', childError, ''), clusterMessages.join);
  assert.equal(deviceFailure('join', childError, 'join refused: Read /work/app.json'), clusterMessages.join);
  assert.equal(deviceFailure('join', childError, 'join refused: Account user@example.com'), clusterMessages.join);
  assert.equal(deviceFailure('join', childError, 'join refused: synthetic-secret'), clusterMessages.join);
  assert.equal(deviceFailure('join', childError, 'join refused: constructor'), clusterMessages.join);
  assert.equal(
    deviceFailure('join', childError, 'join refused: This link is no longer valid: make a new one on the other Mac (Connect a device)'),
    'Connect link expired or used',
  );
  assert.equal(
    deviceFailure('join', childError, 'join refused: the main computer does not answer\nread tcp: i/o timeout: join again'),
    'Main computer unavailable',
  );
  assert.equal(clusterFailure(childError, clusterMessages.signIn), clusterMessages.signIn);
  assert.equal(
    clusterFailure(new Error(deviceFailure('join', { ...childError, signal: 'SIGTERM' }, '')), clusterMessages.join),
    'The main computer did not answer in time.',
  );
});

test('device watchdogs allow the CLI network and retry budgets to finish', () => {
  assert.ok(deviceTimeouts.join > 10_000 + 5_000 + 30_000 + 2 * 60_000);
  assert.ok(deviceTimeouts.signIn > 5_000);
  assert.ok(deviceTimeouts.leave > 60_000 + 5_000);
  assert.equal(deviceTimeouts.logout, 0);
});

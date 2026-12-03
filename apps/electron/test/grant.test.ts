import { test } from 'node:test';
import assert from 'node:assert/strict';
import { grant } from '#src/grant.ts';

test('a daemon that failed to start goes to the page as the reason, with the own host still named', () => {
  assert.deepEqual(grant(null, '100.1.2.3', { state: 'failed', reason: 'the daemon exited at start (exit 1)' }), {
    token: null,
    ownHost: '100.1.2.3',
    failure: 'the daemon exited at start (exit 1)',
    pending: false,
    pairFailure: null,
  });
});

test('a pairing failure reaches the page only while there is no token', () => {
  const up = { state: 'running', reason: '' };
  assert.equal(grant(null, null, up, { pairFailure: 'device.pair refused' }).pairFailure, 'device.pair refused');
  assert.equal(grant('t', null, up, { pairFailure: 'device.pair refused' }).pairFailure, null);
});

test('the token is pending only while the shell is still getting it and nothing failed', () => {
  const up = { state: 'running', reason: '' };
  assert.equal(grant(null, null, up, { pending: true }).pending, true);
  assert.equal(grant('t', null, up, { pending: true }).pending, false);
  assert.equal(grant(null, null, { state: 'failed', reason: 'x' }, { pending: true }).pending, false);
  assert.equal(grant(null, null, up, { pending: false }).pending, false);
});

test('a failure with no reason still says that nothing started; a running or stopped daemon is no failure', () => {
  assert.equal(grant(null, null, { state: 'failed', reason: '' }).failure, 'the daemon did not start');
  assert.equal(grant('t', null, { state: 'running', reason: '' }).failure, null);
  assert.equal(grant('t', null, { state: 'stopped', reason: '' }).failure, null);
});

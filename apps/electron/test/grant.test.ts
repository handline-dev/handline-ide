import { test } from 'node:test';
import assert from 'node:assert/strict';
import { grant, ownOrPair, tokenAgain } from '#src/grant.ts';

test('a daemon that failed to start goes to the page as the reason, with the own host still named', () => {
  assert.deepEqual(
    grant({ token: null, ownHost: '100.1.2.3', owner: { state: 'failed', reason: 'the daemon exited at start (exit 1)' } }),
    {
      token: null,
      ownHost: '100.1.2.3',
      failure: 'the daemon exited at start (exit 1)',
      pending: false,
      pairFailure: null,
    },
  );
});

test('a pairing failure reaches the page only while there is no token', () => {
  const up = { state: 'running', reason: '' };
  assert.equal(grant({ token: null, ownHost: null, owner: up, pairFailure: 'device.pair refused' }).pairFailure, 'device.pair refused');
  assert.equal(grant({ token: 't', ownHost: null, owner: up, pairFailure: 'device.pair refused' }).pairFailure, null);
});

test('the token is pending only while the shell is still getting it and nothing failed', () => {
  const up = { state: 'running', reason: '' };
  assert.equal(grant({ token: null, ownHost: null, owner: up, pending: true }).pending, true);
  assert.equal(grant({ token: 't', ownHost: null, owner: up, pending: true }).pending, false);
  assert.equal(grant({ token: null, ownHost: null, owner: { state: 'failed', reason: 'x' }, pending: true }).pending, false);
  assert.equal(grant({ token: null, ownHost: null, owner: up, pending: false }).pending, false);
});

test('a failure with no reason still says that nothing started; a running or stopped daemon is no failure', () => {
  assert.equal(grant({ token: null, ownHost: null, owner: { state: 'failed', reason: '' } }).failure, 'Handline service did not start');
  assert.equal(grant({ token: 't', ownHost: null, owner: { state: 'running', reason: '' } }).failure, null);
  assert.equal(grant({ token: 't', ownHost: null, owner: { state: 'stopped', reason: '' } }).failure, null);
});

const noPairing = () => Promise.reject(new Error('a runner pairs nothing'));
const noMark = () => null;

test('a joined home whose token was replaced gives the page the new one, and pairs with nothing', async () => {
  const removed = () => assert.fail('a replacement pairing does not read the removal mark');
  assert.deepEqual(await tokenAgain({ refused: 'old', joined: 'new', own: 'mine', pair: noPairing, removed }), {
    token: 'new',
    failure: null,
  });
});

test('a joined home refused with the token it still keeps was removed, and pairs with nothing', async () => {
  assert.deepEqual(await tokenAgain({ refused: 'same', joined: 'same', own: 'mine', pair: noPairing, removed: noMark }), {
    token: null,
    failure: null,
    removed: true,
  });
});

test('the page receives only cluster and master removal details from the removal mark', async () => {
  const removal = { cluster: 'Blue Harbor', by: 'Mina', at: 1_800_000_000 };
  const removed = () => ({ ...removal, kept: ['worktree'] });
  assert.deepEqual(await tokenAgain({ refused: 'same', joined: 'same', own: 'mine', pair: noPairing, removed }), {
    token: null,
    failure: null,
    removed: true,
    removal,
  });
});

test('a home that joined nothing pairs anew only when its own token was refused, not the one of a cluster it left', async () => {
  const asked: boolean[] = [];
  const pair = async (again: boolean) => {
    asked.push(again);
    return { token: 'paired', failure: null };
  };
  for (const refused of ['mine', null, 'the cluster’s']) await tokenAgain({ refused, joined: null, own: 'mine', pair, removed: noMark });
  assert.deepEqual(asked, [true, true, false]);
});

test("the app on a master's Mac takes that Mac's own token and pairs no device of its own, unless that token was just refused", async () => {
  const paired = { token: 'paired', failure: null };
  const pair = async () => paired;
  assert.deepEqual(await ownOrPair({ own: 'mac', refused: null, pair: noPairing }), { token: 'mac', failure: null });
  assert.deepEqual(await ownOrPair({ own: 'mac', refused: 'old', pair: noPairing }), { token: 'mac', failure: null });
  assert.deepEqual(await ownOrPair({ own: 'mac', refused: 'mac', pair }), paired);
  assert.deepEqual(await ownOrPair({ own: null, refused: null, pair }), paired);
});

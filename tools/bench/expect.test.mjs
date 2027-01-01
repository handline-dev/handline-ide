import assert from 'node:assert/strict';
import { test } from 'node:test';
import { expectations, missingSleepingBoard, poll } from './expect.mjs';
import { Missing } from './results.mjs';

test('delivery checks compare with the saved count and reject another landing', async () => {
  let count = 1;
  const laptop = { name: 'Laptop', async rpc(method) {
    if (method === 'task.get') return { deliveries: Array.from({ length: count }, () => ({ outcome: 'landed' })) };
    throw new Error('unexpected method');
  } };
  const check = expectations(() => laptop).task(laptop, 1);
  const baseline = await check.landedCount();
  count++;
  await check.deliveredOnce(baseline, { settleMs: 0 });
  count++;
  await assert.rejects(check.deliveredOnce(baseline, { settleMs: 0 }), /2 new deliveries/);
  await assert.rejects(check.deliveredOnce(undefined), /capture the landed count/);
});

test('the sleeping board is missing only with both door failures and a listed running relay', async () => {
  const error = new Error('the app has no reachable team door');
  error.benchDoors = {
    direct: 'wss://[::1]:1234/rpc', relay: 'ws://127.0.0.1:1235/rpc',
    failures: [{ url: 'wss://[::1]:1234/rpc', error: 'RPC connection timed out' },
      { url: 'ws://127.0.0.1:1235/rpc', error: 'RPC connection failed' }],
    state: { relayListed: true, engineFailed: false, master: false },
  };
  await assert.rejects(poll('board', async () => { throw error; }, Boolean, 1, (last) => missingSleepingBoard(last, true)), Missing);
  error.benchDoors.state.relayListed = false;
  await assert.rejects(poll('board', async () => { throw error; }, Boolean, 1, (last) => missingSleepingBoard(last, true)), (last) => last === error);
  error.benchDoors.state.relayListed = true;
  assert.equal(missingSleepingBoard(error, false), false);
  error.benchDoors.failures[1].error = 'RPC connection timed out';
  assert.equal(missingSleepingBoard(error, true), false);
});

test('placement checks match the agent node to the named device', async () => {
  const board = { name: 'Board', async rpc(method) {
    if (method === 'task.get') return { acting: 'seat-key', state: 'doing' };
    if (method === 'agents.list') return { agents: [
      { key: 'other-seat', name: 'seat-key', node: 'node-laptop', task: { id: 2 } },
      { key: 'seat-key', name: 'worker', node: 'node-mini', task: { id: 1 } },
    ] };
    throw new Error('unexpected method');
  } };
  const mini = { name: 'Mini', async node() { return 'node-mini'; } };
  await expectations((name) => name === 'Mini' ? mini : board).task(board, 1).runsOn('Mini');
});

test('a timed out successful read is missing, while a read error stays a failure', async () => {
  await assert.rejects(poll('placement', async () => { throw new Error('first read'); }, Boolean, 0), /first read/);
  await assert.rejects(poll('placement', async () => null, Boolean, 1), Missing);
  await assert.rejects(poll('placement', async () => { throw new Error('connection lost'); }, Boolean, 1), /connection lost/);
  await assert.rejects(poll('board', async () => { throw new Error('relay: no main computer answered on the relay'); }, Boolean, 1), Missing);
  await assert.rejects(poll('board', async () => { throw new Error('the app has no reachable team door'); }, Boolean, 1), (error) => !(error instanceof Missing));
});

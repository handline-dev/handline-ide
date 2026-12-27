import assert from 'node:assert/strict';
import { test } from 'node:test';
import { finishRun } from './cleanup.mjs';

test('a stop failure keeps the run and skips disposal', async () => {
  const stopped = [];
  let dropped = false;
  const result = await finishRun(['one', 'two'], false, async (device, keep) => {
    stopped.push([device, keep]);
    if (device === 'one') throw new Error('stop failed');
  }, async () => { dropped = true; });
  assert.equal(result.keep, true);
  assert.match(result.failure.message, /stop failed/);
  assert.deepEqual(stopped, [['one', true], ['two', true]]);
  assert.equal(dropped, false);
});

test('a server deletion failure keeps its recovery record', async () => {
  const stopped = [];
  const result = await finishRun(['one'], false, async (device, keep) => { stopped.push([device, keep]); }, async () => {
    throw new Error('server did not delete the run');
  });
  assert.equal(result.keep, true);
  assert.match(result.failure.message, /server did not delete/);
  assert.deepEqual(stopped, [['one', true], ['one', false]]);
});

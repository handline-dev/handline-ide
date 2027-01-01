import { strict as assert } from 'node:assert';
import { test } from 'node:test';
import { runningList, runningStop } from '#src/running.ts';

test('running servers expose their listen addresses with their ports', () => {
  const things = runningList({}, null, '2027-01-01T00:00:00.000Z').things;
  assert.deepEqual(things[0].listeners, [{ address: '127.0.0.1', port: 5173 }]);
  assert.deepEqual(things[1].listeners, [{ address: '0.0.0.0', port: 4173 }]);
  assert.deepEqual(things[2].listeners, []);
});

test('running.stop validates every id before stopping anything', () => {
  const owner = {};
  const at = '2027-01-01T00:00:00.000Z';
  const id = runningList(owner, null, at).things[0].id;
  const invalid = { rpc: -32602, data: { code: 'bad_request', field: 'ids' } };
  assert.throws(() => runningStop(owner, at, ['malformed']), invalid);
  assert.throws(() => runningStop(owner, at, [id, 'malformed']), invalid);
  assert.equal(runningList(owner, null, at).things.length, 3);
  assert.equal(runningStop(owner, at, [id]).results[0].stopped, true);
  assert.equal(runningStop(owner, at, ['/']).results[0].stopped, false);
});

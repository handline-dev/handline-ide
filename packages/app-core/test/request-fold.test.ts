import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { PendingRequest } from '@handline/client';
import { foldTurn, kindOf } from '#src/request-fold.ts';

const row = (id: string, kind: string, opts: { over?: Record<string, unknown>; cluster?: string } = {}) => ({
  cluster: opts.cluster ?? '',
  p: { source: 'proposal', id, task: null, items: [], proposal: { kind, ...opts.over } } as unknown as PendingRequest,
});

test('two proposals of one kind fold where the first stands; a lone one stays single', () => {
  const out = foldTurn([row('1', 'settings'), row('2', 'hang'), row('3', 'settings')]);
  assert.equal(out.length, 2);
  assert.deepEqual(
    out.map((f) => ('one' in f ? 'one' : f.rows.length)),
    [2, 'one'],
  );
});

test('bundles, secrets, running runs, rows on a task and a joined Mac never fold', () => {
  assert.equal(kindOf(row('1', 'bundle').p), null);
  assert.equal(kindOf(row('1', 'secret').p), null);
  assert.equal(kindOf(row('1', 'run', { over: { run: { state: 'running' } } }).p), null);
  assert.equal(kindOf({ ...row('1', 'settings').p, task: 4 }), null);
  assert.equal(foldTurn([row('1', 'settings', { cluster: 'mac' }), row('2', 'settings', { cluster: 'mac' })]).length, 2);
});

test('two stopped agents fold into one restart row; a lone one stays single', () => {
  const stopped = (id: string) => ({ cluster: '', p: { source: 'stopped_agent', id, task: null, items: [] } as unknown as PendingRequest });
  assert.deepEqual(
    foldTurn([stopped('a'), stopped('b')]).map((f) => ('one' in f ? 'one' : f.kind)),
    ['restart'],
  );
  assert.deepEqual(
    foldTurn([stopped('a')]).map((f) => ('one' in f ? 'one' : f.kind)),
    ['one'],
  );
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { holdTopRecord } from '#src/index.ts';

type R = { k: 'rec' | 'msg' | 'quiet' };
const rec = (r: R) => r.k === 'rec';
const quiet = (r: R) => r.k === 'quiet';
const rows = (...ks: R['k'][]): R[] => ks.map((k) => ({ k }));

test('a record at the top is held while older lines remain', () => {
  assert.deepEqual(holdTopRecord(rows('rec', 'msg'), true, rec, quiet), { rows: rows('msg'), held: true });
});

test('lines that draw nothing above it do not count as above', () => {
  assert.deepEqual(holdTopRecord(rows('quiet', 'rec', 'msg'), true, rec, quiet), { rows: rows('msg'), held: true });
});

test('a line above it, or no older lines, shows it', () => {
  assert.deepEqual(holdTopRecord(rows('msg', 'rec'), true, rec, quiet).held, false);
  assert.deepEqual(holdTopRecord(rows('rec'), false, rec, quiet), { rows: rows('rec'), held: false });
});

test('a chat that is only the record holds it whole', () => {
  assert.deepEqual(holdTopRecord(rows('rec'), true, rec, quiet), { rows: [], held: true });
});

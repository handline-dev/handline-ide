import { test } from 'node:test';
import assert from 'node:assert/strict';
import { holdTopRecord } from '#src/chatView.ts';

type R = { k: 'rec' | 'msg' | 'quiet' | 'card' };
const rec = (r: R) => r.k === 'rec';
const bound = (r: R) => r.k === 'msg';
const rows = (...ks: R['k'][]): R[] => ks.map((k) => ({ k }));

test('a record at the top is held while older lines remain', () => {
  assert.deepEqual(holdTopRecord(rows('rec', 'msg'), { older: true, isRecord: rec, bound }), { rows: rows('msg'), held: true });
});

test('lines that draw nothing above it do not count as above', () => {
  assert.deepEqual(holdTopRecord(rows('quiet', 'rec', 'msg'), { older: true, isRecord: rec, bound }), { rows: rows('msg'), held: true });
});

test('a line above it, or no older lines, shows it', () => {
  assert.deepEqual(holdTopRecord(rows('msg', 'rec'), { older: true, isRecord: rec, bound }).held, false);
  assert.deepEqual(holdTopRecord(rows('rec'), { older: false, isRecord: rec, bound }), { rows: rows('rec'), held: false });
});

test('a chat that is only the record holds it whole', () => {
  assert.deepEqual(holdTopRecord(rows('rec'), { older: true, isRecord: rec, bound }), { rows: [], held: true });
});

test('a task card above the record is not above it: a run joins across it, so the record stays held', () => {
  assert.deepEqual(holdTopRecord(rows('card', 'rec', 'msg'), { older: true, isRecord: rec, bound }), { rows: rows('msg'), held: true });
  assert.deepEqual(holdTopRecord(rows('msg', 'card', 'rec'), { older: true, isRecord: rec, bound }).held, false);
});

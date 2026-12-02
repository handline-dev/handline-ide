import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fileAt, fileEstimate, fileGroups } from '#src/index.ts';

test('files group by folder in runs, keeping their order and place', () => {
  const g = fileGroups(['a/x.ts', 'a/y.ts', 'a/b/z.ts', 'a/w.ts', 'top.md']);
  assert.deepEqual(
    g.map((x) => [x.dir, x.files.map((f) => `${f.name}@${f.at}`)]),
    [
      ['a', ['x.ts@0', 'y.ts@1']],
      ['a/b', ['z.ts@2']],
      ['a', ['w.ts@3']],
      ['', ['top.md@4']],
    ],
  );
});

test('a filter keeps the paths holding it, any case, with their places', () => {
  const g = fileGroups(['src/Town.tsx', 'src/main.tsx', 'test/town.test.ts'], ' TOWN ');
  assert.deepEqual(
    g.flatMap((x) => x.files.map((f) => f.at)),
    [0, 2],
  );
  assert.deepEqual(fileGroups(['a.ts'], 'zzz'), []);
});

test('the file at a scroll position is the last starting at or above it', () => {
  const starts = [0, 100, 250, 900];
  assert.equal(fileAt(starts, -5), 0);
  assert.equal(fileAt(starts, 0), 0);
  assert.equal(fileAt(starts, 99), 0);
  assert.equal(fileAt(starts, 100), 1);
  assert.equal(fileAt(starts, 899), 2);
  assert.equal(fileAt(starts, 1e9), 3);
  assert.equal(fileAt([], 10), 0);
});

test('an estimate grows with lines and counts at least one', () => {
  assert.equal(fileEstimate(0), fileEstimate(1));
  assert.ok(fileEstimate(100) > fileEstimate(10));
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fileEstimate, fileMostShown, fileGroups } from '#src/diff-index.ts';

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

test('the file marked is the one that shows most in view', () => {
  const spans = [
    { start: 0, end: 100 },
    { start: 112, end: 300 },
    { start: 312, end: 900 },
  ];
  assert.equal(fileMostShown(spans, 0, 400), 1); // 100 of the first, 188 of the second, 88 of the third
  assert.equal(fileMostShown(spans, 80, 600), 2); // the one starting lower shows more
  assert.equal(fileMostShown(spans, 0, 50), 0);
  assert.equal(fileMostShown(spans, 5000, 6000), 0);
  assert.equal(fileMostShown([], 0, 10), 0);
});

test('an estimate grows with lines and counts at least one', () => {
  assert.equal(fileEstimate(0), fileEstimate(1));
  assert.ok(fileEstimate(100) > fileEstimate(10));
});

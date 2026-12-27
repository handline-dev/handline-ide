import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';
import { fileOf } from '#src/taskchanges.ts';
import { fixtureCommits } from '#src/seedcommits.ts';

test("task.changes serves a seeded task's two commits, the whole task's files and one commit's, the diff of the files asked for, and names a bad or unknown one", async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const files = [
    { repo: 'handline', path: 'apps/web/src/term/Pane.tsx' },
    { repo: 'handline', path: 'apps/web/src/term/scroll.ts' },
  ];
  const all = await s.client.call('task.changes', { task: 1688, files });
  assert.deepEqual(
    all.commits.map((c) => [c.landed, c.branch, c.files, c.added]),
    [
      [true, 'main', 1, 2],
      [false, 'main', 2, 2],
    ],
  );
  assert.deepEqual(
    all.files.map((f) => [f.path, f.added, f.deleted]),
    [
      ['apps/web/src/term/Pane.tsx', 3, 1],
      ['apps/web/src/term/scroll.ts', 1, 0],
    ],
  );
  assert.equal(all.commit, null);
  assert.match(all.diff, /\+export const keepScroll[\s\S]*scroll\.ts/);
  assert.equal(all.diff.split('diff --git a/apps/web/src/term/Pane.tsx').length, 2, 'a file of consecutive commits has one section');
  const bare = await s.client.call('task.changes', { task: 1688 });
  assert.deepEqual([bare.diff, bare.files.length], ['', 2]);
  const scroll = await s.client.call('task.changes', { task: 1688, files: files.slice(1) });
  assert.ok(scroll.diff.includes('scroll.ts') && !scroll.diff.includes('Pane.tsx'));
  const one = await s.client.call('task.changes', { task: 1688, commit: 'f0e1d2c3' });
  assert.equal(one.commit, 'f0e1d2c3b4a5968778695a4b3c2d1e0f98765432');
  assert.deepEqual(
    one.files.map((f) => f.added),
    [1, 1],
  );
  assert.equal(one.commits.length, 2);
  const none = await s.client.call('task.changes', { task: 1690 });
  assert.deepEqual([none.commits, none.files, none.diff], [[], [], '']);
  const errs = await Promise.all(
    [{ task: 'T1' }, { task: 1688, commit: 'zz' }, { task: 1688, files: ['x'] }, { task: 999999 }, { task: 1690, commit: 'f0e1d2c3' }].map(
      async (p) => ((await s.client.call('task.changes', p as never).catch((e) => e)) as RpcError).data?.code,
    ),
  );
  assert.deepEqual(errs, ['bad_request', 'bad_request', 'bad_request', 'not_found', 'not_found']);
  s.client.close();
});

test('task.file reads the seeded committed lines and refuses other sections', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const repo = 'handline';
  const path = 'contract/fixtures/context.txt';
  const changes = await s.client.call('task.changes', { task: 1650, files: [{ repo, path }] });
  assert.equal(changes.sections.length, 1);
  const commit = changes.sections[0].commit;
  const page = await s.client.call('task.file', { task: 1650, repo, path, commit, from: 12, to: 15 });
  assert.deepEqual(page, { lines: ['line 12', 'line 13', 'line 14', 'line 15'], total: 120, from: 12, to: 15 });
  const end = await s.client.call('task.file', { task: 1650, repo, path, commit, from: 119, to: 300 });
  assert.deepEqual(end, { lines: ['line 119', 'line 120'], total: 120, from: 119, to: 120 });
  await assert.rejects(s.client.call('task.file', { task: 1650, repo, path: 'other', commit, from: 1, to: 2 }));
  s.client.close();
});

test('task.file refuses a binary section even when the seed has text', () => {
  const commits = fixtureCommits(() => '2026-01-01T00:00:00Z');
  const file = commits[0].files[0];
  file.binary = true;
  assert.throws(() =>
    fileOf(
      { task: 1, repo: file.repo, path: file.path, commit: commits[0].sha, from: 1, to: 2 },
      {
        find: () => ({ id: 1, commits }),
      },
    ),
  );
});

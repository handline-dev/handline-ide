import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Task } from '@handline/client';
import { taskAfter } from '#src/tasks.ts';

const task = (state: string): Task => ({
  id: 7,
  from: 'founder',
  to: 'a',
  title: 't',
  state,
  time_box: null,
  parent: null,
  created: '2026-01-01T00:00:00Z',
  delivered: null,
  done: null,
  hold_reason: null,
  block_reason: null,
  evidence: null,
});

test('done, queue and draft move a task only along transitions the daemon is known to make', () => {
  assert.equal(taskAfter({ verb: 'done', task: task('doing'), now: 'now' })?.state, 'done');
  assert.equal(taskAfter({ verb: 'done', task: task('doing'), now: 'now' })?.done, 'now');
  assert.equal(taskAfter({ verb: 'queue', task: task('draft'), now: 'now' })?.state, 'queued');
  assert.equal(taskAfter({ verb: 'draft', task: task('queued'), now: 'now' })?.state, 'draft');
  assert.equal(taskAfter({ verb: 'done', task: task('discarded'), now: 'now' }), undefined);
  assert.equal(taskAfter({ verb: 'queue', task: task('doing'), now: 'now' }), undefined);
});

test('an edit changes only the fields it names', () => {
  const after = taskAfter({ verb: 'edit', task: task('queued'), now: 'now', edit: { title: 'new' } })!;
  assert.equal(after.title, 'new');
  assert.equal(after.to, 'a');
  assert.equal(taskAfter({ verb: 'edit', task: task('queued'), now: 'now', edit: { owner: 'b' } })!.to, 'b');
});

test('a verb whose result depends on the daemon changes nothing', () => {
  for (const verb of ['reopen', 'release', 'withdraw'] as const)
    assert.equal(taskAfter({ verb, task: task('doing'), now: 'now' }), undefined);
});

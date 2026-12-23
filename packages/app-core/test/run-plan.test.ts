import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Task } from '@handline/client';
import { isChanging, runPlanOf } from '#src/run-plan.ts';

const draft = (id: number, more: Partial<Task> = {}) => ({ id, state: 'draft', from: 'a.lead', ...more }) as Task;

test('a draft with its opener on top is changing; a founder turn is not', () => {
  assert.equal(isChanging(draft(1, { turns: [{ agent: 'a.lead' }] as Task['turns'] })), true);
  assert.equal(isChanging(draft(1, { turns: [{ agent: 'human' }] as Task['turns'] })), false);
  assert.equal(isChanging(draft(1)), false);
});

test('skipped and changing drafts leave the run and hold what waits on them', () => {
  const drafts = [draft(1), draft(2, { blocked_by: [1] }), draft(3), draft(4, { turns: [{ agent: 'a.lead' }] as Task['turns'] })];
  const plan = runPlanOf({ drafts, open: new Set([1, 2, 3, 4]), skipped: new Set([1]) });
  assert.deepEqual(
    plan.runs.map((d) => d.id),
    [2, 3],
  );
  assert.deepEqual([plan.now, plan.wait, plan.left], [1, 1, 2]);
  assert.deepEqual(plan.leftBehind(drafts[1]), [1]);
});

test('an ask to change puts the opener on top, unless a person opened it or the opener owns it', async () => {
  const { changeTurn } = await import('#src/run-plan.ts');
  assert.equal(changeTurn({ from: 'a.lead', to: 'a.ui' }), 'a.lead');
  assert.equal(changeTurn({ from: 'a.lead', to: 'a.lead' }), undefined);
  assert.equal(changeTurn({ from: 'p1', to: 'a.ui' }), undefined);
});

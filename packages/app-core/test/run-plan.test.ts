import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Task } from '@handline/client';
import { isChanging, planDrafts, runPlanOf, runsAtOnce } from '#src/run-plan.ts';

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

test('Run starts one draft at once only when it waits on nothing and is not being changed', () => {
  const done = draft(1, { state: 'done' });
  const gone = draft(4, { state: 'discarded' });
  const { live, drafts, open } = planDrafts([done, draft(2, { blocked_by: [3] }), draft(3), gone]);
  assert.deepEqual([live.length, drafts.map((d) => d.id), [...open]], [3, [2, 3], [2, 3]]);
  assert.equal(runsAtOnce([drafts[1]], open), true);
  assert.equal(runsAtOnce([drafts[0]], open), false);
  assert.equal(runsAtOnce(drafts, open), false);
  // Where the apps differed: the Mac started a draft its opener was changing.
  const changing = draft(5, { turns: [{ agent: 'a.lead' }] as Task['turns'] });
  assert.equal(runsAtOnce([changing], new Set()), false);
});

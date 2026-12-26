import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';
import { PULL_ASK_SEEDS } from '#src/seeds-pull-asks.ts';

test('requests.view carries the pull request of each row that asks about one, and Merge is an Approve', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  PULL_ASK_SEEDS['pull-asks'](s.daemon);
  const view = await s.client.call('requests.view', {});
  const rows = view.turn.filter((r) => r.pull);
  assert.deepEqual(rows.map((r) => [r.pull!.number, r.pull!.kind, r.pull!.why, r.need]).sort(), [
    [128, 'merge', null, 'approval'],
    [131, 'fix', 'checks_failed', 'approval'],
    [133, 'fix', 'changes_requested', 'approval'],
  ]);
  const merge = rows.find((r) => r.pull!.number === 128)!;
  await s.client.call('task.ok', { task: merge.task!, ready: merge.pull!.ready, request_id: 'r1' });
  assert.ok(!(await s.client.call('requests.view', {})).turn.some((r) => r.task === merge.task), 'the answered row leaves');
  s.client.close();
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('a run proposal is its task row in requests.view, a running one is listed apart in no count, and a question beside a run is one row', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'run-asks');
  await client.start();
  const v = await client.call('requests.view', {});
  const mine = v.turn.filter((r) => r.task === 9401 || r.task === 9403);
  assert.deepEqual(
    mine.map((r) => [r.task, r.need, r.proposal?.id]),
    [
      [9403, 'proposal', 962],
      [9401, 'proposal', 960],
    ],
  );
  assert.equal(mine.find((r) => r.task === 9403)?.items.length, 1); // the question beside the run
  assert.deepEqual(
    v.running.map((r) => [r.task, r.need, r.proposal?.run?.state]),
    [[9402, 'running', 'running']],
  );
  assert.equal(v.counts.turn, v.turn.length);
  client.close();
});

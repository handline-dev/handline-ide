import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

test('daemon.slow lists no spell until one is recorded, then the one behind the slow need', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  assert.deepEqual(await s.client.call('daemon.slow', {}), { spells: [] });

  applySeeds(s.daemon, 'slow');
  const { spells } = await s.client.call('daemon.slow', {});
  const [need] = (await s.client.call('daemon.status', {})).needs_you ?? [];
  assert.equal(spells.length, 1);
  assert.deepEqual(
    [spells[0]?.started_at, spells[0]?.ended_at, spells[0]?.seconds, spells[0]?.causes],
    [need?.since, null, need?.slow?.seconds, need?.slow?.causes],
  );
});

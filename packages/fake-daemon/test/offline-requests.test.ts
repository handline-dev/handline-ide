import assert from 'node:assert/strict';
import { test } from 'node:test';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

const HOUR_MS = 3_600_000;

test('a machine offline for an hour is one row with its movable tasks, until they move or it is put off', async (t) => {
  let ahead = 0;
  const { daemon, client } = setup({ daemon: { now: () => new Date(Date.now() + ahead) } });
  t.after(() => client.close());
  applySeeds(daemon, ['runs-on']);
  await client.start();
  const view = async () => {
    const { turn, later } = await client.call('requests.view', {});
    const of = (rows: typeof turn) => rows.filter((r) => r.source === 'offline_device');
    return { turn: of(turn), later: of(later) };
  };
  ahead = -HOUR_MS / 2; // 42 minutes after it was last heard
  assert.deepEqual((await view()).turn, []);
  ahead = 0;
  const [row] = (await view()).turn;
  assert.equal(row.title, "Ben's Air is offline");
  assert.ok(row.offline_device);
  assert.deepEqual(
    row.offline_device.tasks.map((x) => x.task),
    [9602, 9609],
  );
  await client.call('task.move', { ...row.offline_device.tasks[0], to: 'shared' });
  assert.deepEqual(
    (await view()).turn[0].offline_device?.tasks.map((x) => x.task),
    [9609],
  );
  const until = new Date(Date.now() + HOUR_MS).toISOString();
  await client.call('prefs.set', { changes: { nav: { later: { [`offline_device:${row.id}`]: { until } } } } });
  const put = await view();
  assert.deepEqual([put.turn.length, put.later.length], [0, 1]);
});

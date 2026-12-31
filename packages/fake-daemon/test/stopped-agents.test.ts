import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { RequestsChange } from '@handline/contract';
import { setup, until } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

const rowsOf = async (client: ReturnType<typeof setup>['client']) => {
  const { turn, counts } = await client.call('requests.view', {});
  return { rows: turn.filter((r) => r.source === 'stopped_agent'), count: counts.turn };
};

test('a stopped agent with work is one row that goes when its Restart runs', async (t) => {
  const { daemon, client } = setup();
  t.after(() => client.close());
  applySeeds(daemon, ['stopped-agent']);
  await client.start();
  const { rows } = await rowsOf(client);
  assert.equal(rows.length, 1);
  assert.equal(rows[0].title, 'steady stopped answering');
  assert.deepEqual(rows[0].stopped_agent?.tasks, [9801]);
  await client.call('session.restart', { agent: 'studio.steady' });
  assert.equal((await rowsOf(client)).rows.length, 0);
});

test('seven stopped agents are seven rows, each title by its kind', async (t) => {
  const { daemon, client } = setup();
  t.after(() => client.close());
  applySeeds(daemon, ['stopped-agents']);
  await client.start();
  const { rows } = await rowsOf(client);
  assert.equal(rows.length, 7);
  assert.equal(rows.filter((r) => r.title.endsWith("didn't start")).length, 5);
});

for (const method of ['session.restart', 'agent.unstall'] as const)
  test(`${method} tells a subscriber the row is gone`, async (t) => {
    const { daemon, client } = setup();
    t.after(() => client.close());
    applySeeds(daemon, ['stopped-agent']);
    await client.start();
    const patches: RequestsChange[] = [];
    client.onEvent((event) => {
      if (event.type === 'for_you.changed') patches.push(event.data.requests as RequestsChange);
    });
    await client.subscribe(['for_you']);
    await client.call(method, { agent: 'studio.steady' });
    await until(() => patches.length > 0, 'Requests patch');
    const rows = Object.values(patches.at(-1)!.view.rows.turn);
    assert.equal(rows.filter((r) => r.source === 'stopped_agent').length, 0);
  });

test('a refused restart says why in one plain line and keeps the row', async (t) => {
  const { daemon, client } = setup();
  t.after(() => client.close());
  applySeeds(daemon, ['stopped-agent-refused']);
  await client.start();
  await assert.rejects(client.call('session.restart', { agent: 'studio.steady' }), /Mac mini is offline/);
  assert.equal((await rowsOf(client)).rows.length, 1);
});

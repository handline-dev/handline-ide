import { test } from 'node:test';
import assert from 'node:assert/strict';
import { TASK_STATE_GROUPS } from '@handline/contract';
import { setup } from '#src/helpers.ts';

test('tasks.list state takes the contract groups as the daemon does', async () => {
  const { client } = setup();
  await client.start();
  const all = (await client.call('tasks.list', { all: true, limit: 200 })).items;
  for (const want of ['open', 'closed', 'draft', 'queued', 'doing', 'done', 'discarded']) {
    const p = ['closed', 'done', 'discarded'].includes(want)
      ? { state: want, order: 'closed' as const, limit: 200 }
      : { state: want, limit: 200 };
    const got = (await client.call('tasks.list', p)).items.map((t) => t.id).sort();
    const exp = all
      .filter((t) => (TASK_STATE_GROUPS[want] ?? [want]).includes(t.state))
      .map((t) => t.id)
      .sort();
    assert.deepEqual(got, exp, want);
  }
});

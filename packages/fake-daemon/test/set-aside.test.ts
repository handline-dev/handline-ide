import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('a set-aside board lists what it holds, and a comment put back with its task goes under the task it became', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  const at = '2026-12-01T10:00:00Z';
  daemon.admin.asides.keep('d-laptop', {
    board: 'db.set-aside-1.sqlite',
    split: { at, tasks: 10, comments: 40, requests: 90 },
    items: [
      { kind: 'task', id: 11, at, who: 'a2', to: 'a3', task: 11, task_title: 'made there', task_here: null, text: 'brief' },
      { kind: 'comment', id: 41, at, who: 'a3', task: 11, task_title: 'made there', task_here: null, text: 'on it' },
    ],
  });
  await client.start();
  const listed = (await client.call('device.set_aside', { device: 'd-laptop' })) as { items: unknown[] };
  assert.equal(listed.items.length, 2);
  const early = (await client.call('device.put_back', {
    device: 'd-laptop',
    items: [{ kind: 'comment', id: 41 }],
    request_id: 'sa-1',
  })) as {
    refused: { id: number }[];
  };
  assert.deepEqual(
    early.refused.map((r) => r.id),
    [41],
  );
  const both = (await client.call('device.put_back', {
    device: 'd-laptop',
    items: [
      { kind: 'comment', id: 41 },
      { kind: 'task', id: 11 },
    ],
    request_id: 'sa-2',
  })) as { put: { kind: string }[]; refused: unknown[] };
  assert.deepEqual(
    both.put.map((r) => r.kind),
    ['task', 'comment'],
  );
  assert.equal(((await client.call('device.set_aside', { device: 'd-laptop' })) as { items: unknown[] }).items.length, 0);
  await assert.rejects(client.call('device.set_aside', { device: 'd-studio' }), (e: RpcError) => e.data?.gate === 'board');
  await assert.rejects(client.call('device.set_aside', { device: 'nope' }), (e: RpcError) => e.data?.gate === 'kind');
  client.close();
});

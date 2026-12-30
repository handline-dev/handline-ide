import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { RequestsChange } from '@handline/client';
import { setup, until } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

const ARCH = 'handline.architect'; // local-ref-ok: a fixture agent name

test('requests.view lists each request in progress with the state of the work done for it', async (t) => {
  const { daemon, client } = setup({});
  t.after(() => client.close());
  applySeeds(daemon, ['requests-in-progress']);
  await client.start();
  const view = await client.call('requests.view', {});
  const rows = view.in_progress.filter((r) => r.task >= 9400 && r.task < 9500);
  assert.deepEqual(
    rows.map((r) => [r.task, r.state, r.later, r.stopped.map((s) => `${s.task} ${s.reason}`), r.next?.behind ?? null]),
    [
      [9401, 'running', false, [], null],
      [9402, 'running', false, ['9403 usage_limit'], null],
      [9405, 'stopped', false, ['9405 usage_limit'], null],
      [9406, 'stopped', false, ['9406 device_offline'], null],
      [9407, 'stopped', false, ['9407 stopped'], null],
      [9408, 'stopped', false, ['9408 paused'], null],
      [9409, 'up_next', false, [], 'other_work'],
      [9410, 'up_next', false, [], 'other_request'],
      [9411, 'up_next', false, [], null],
      [9412, 'up_next', true, [], null],
      [9413, 'your_turn', false, [], null],
    ],
  );
  assert.deepEqual(rows.find((r) => r.task === 9410)!.next, {
    task: 9410,
    title: 'Theme the charts',
    agent: 'handline.build', // local-ref-ok: a seeded agent
    behind: 'other_request',
  });
  assert.ok(rows.every((r) => r.since !== null));
  assert.ok(!view.ended.some((r) => rows.some((x) => x.task === r.task)));
});

test('a request answered during its work is ended once all the work ends unseen, and counted once', async (t) => {
  const { daemon, client } = setup({});
  t.after(() => client.close());
  await client.start();
  const changes: RequestsChange[] = [];
  client.onEvent((e) => {
    const { requests } = e.data as { requests?: RequestsChange };
    if (e.topic === 'for_you' && requests) changes.push(requests);
  });
  await client.call('subscribe', { topics: ['for_you'] });
  const before = (await client.call('requests.view', {})).counts.new;
  const at = new Date().toISOString();
  const request = { from: 'human', to: ARCH, title: 'Ship the page', request: 9501, my_request: true, requested_by: 'p1' };
  daemon.tasks.seed({ ...request, id: 9501, state: 'done', done: at, decided: { at, ask: 'A or B?', answer: 'A' } });
  daemon.tasks.seed({ id: 9502, from: ARCH, to: ARCH, title: 'Write its test', state: 'queued', request: 9501 });
  daemon.requests.add({ task: 9501, seen: false });
  const read = async () => {
    const v = await client.call('requests.view', {});
    const decided = v.decided.find((d) => d.task?.id === 9501);
    return {
      going: v.in_progress.some((r) => r.task === 9501),
      ended: v.ended.some((r) => r.task === 9501),
      decided: decided ? decided.new : null,
      new: v.counts.new - before,
    };
  };
  assert.deepEqual(await read(), { going: true, ended: false, decided: false, new: 0 });
  daemon.tasks.seed({ id: 9502, from: ARCH, to: ARCH, title: 'Write its test', state: 'done', request: 9501 });
  daemon.requests.add({ task: 9999 }); // any change tells for_you
  assert.deepEqual(await read(), { going: false, ended: true, decided: null, new: 1 });
  await until(() => changes.at(-1)?.view.ended?.some((r) => r.task === 9501) === true);
  assert.ok(!changes.at(-1)!.view.in_progress!.some((r) => r.task === 9501));
  await client.call('task.seen', { task: 9501, request_id: 'seen' });
  assert.deepEqual(await read(), { going: false, ended: false, decided: false, new: 0 });
});

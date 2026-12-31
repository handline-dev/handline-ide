import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { second, setup } from '#src/helpers.ts';

const ARCH = 'handline.architect'; // local-ref-ok

async function request() {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const add = async (request_id: string, extra: Record<string, unknown> = {}) =>
    (await s.client.call('task.new', { owner: ARCH, title: request_id, body: 'b', request_id, ...extra })).task;
  const root = await add('root');
  const work = [await add('under', { request: root }), await add('draft', { request: root, draft: true })];
  const agent = second(s.daemon, s.net, { client: ARCH, role: 'agent', name: ARCH });
  await agent.start();
  const state = async (task: number) => (await s.client.call('task.get', { task })).state;
  const close = () => {
    agent.close();
    s.client.close();
  };
  return { ...s, agent, root, work, state, close };
}

test('a person discards a request with its open work only when they say so, one call or a batch', async () => {
  for (const batch of [false, true]) {
    const { client, root, work, state, close } = await request();
    const target = batch ? { tasks: [root], reason: 'moot' } : { task: root };
    const said = await client.call('task.discard', { ...target, request_id: 'd1' }).catch((e: RpcError) => e);
    assert.ok(work.every((id) => (said as RpcError).message.includes(`T${id}`)));
    assert.equal(await state(root), 'queued');
    await client.call('task.discard', { ...target, confirm_request_work: true, request_id: 'd2' });
    for (const id of [root, ...work]) assert.equal(await state(id), 'discarded');
    close();
  }
});

test('an agent never discards a request that open work serves, and work discards alone', async () => {
  const { client, agent, root, work, state, close } = await request();
  const call = agent.call('task.discard', { task: root, reason: 'no', confirm_request_work: true, request_id: 'a1' });
  await assert.rejects(call, /deal with it first/);
  await client.call('task.discard', { task: work[0], request_id: 'd3' });
  assert.equal(await state(root), 'queued');
  assert.equal(await state(work[1]), 'draft');
  close();
});

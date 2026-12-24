import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

const A = 'handline.term-build';

test('agent.jobs lists what a test set; a job that is stoppable stops alone, another only with all of them', async () => {
  const { client, daemon } = setup();
  await client.start();
  await client.startSession(A);
  const s = daemon.sessions.get(A)!;
  s.jobs = [
    { id: 'b1', type: 'shell', name: 'shell: build', started: 10, output: ['ok'] },
    { id: 'a1', type: 'subagent', name: 'review', started: null, output: null },
  ];
  const listed = await client.call('agent.jobs', { agent: A });
  assert.deepEqual(
    listed.jobs.map((j) => j.id),
    ['b1', 'a1'],
  );
  assert.equal(listed.stop_all, true);
  await assert.rejects(
    client.call('agent.job.stop', { agent: A, job: 'a1', request_id: 'aj-1' }),
    (e: RpcError) => e.code === 'refused' && e.gate === 'state',
  );
  await client.call('agent.job.stop', { agent: A, job: 'b1', request_id: 'aj-2' });
  assert.deepEqual(
    (await client.call('agent.jobs', { agent: A })).jobs.map((j) => j.id),
    ['a1'],
  );
  await client.call('agent.jobs.stop', { agent: A, request_id: 'aj-3' });
  assert.deepEqual(
    (await client.call('agent.jobs', { agent: A })).jobs.map((j) => j.id),
    ['a1'],
  );
  s.jobs = [];
  await assert.rejects(
    client.call('agent.jobs.stop', { agent: A, request_id: 'aj-4' }),
    (e: RpcError) => e.code === 'refused' && e.gate === 'state',
  );
  client.close();
});

test('agent.server.stop drops the listed server on that port from the agent view, and refuses one not listed', async () => {
  const { client, daemon } = setup();
  await client.start();
  await client.startSession(A);
  daemon.sessions.get(A)!.fx.view = {
    servers: [
      { port: 5173, address: '127.0.0.1', command: 'vite', pid: 1, since: new Date().toISOString(), page: true },
      { port: 8080, address: '0.0.0.0', command: 'http.server', pid: 2, since: new Date().toISOString(), page: true },
    ],
  };
  await client.call('agent.server.stop', { agent: A, port: 5173, request_id: 'as-1' });
  assert.deepEqual(
    daemon.sessions.get(A)!.fx.view?.servers?.map((s) => s.port),
    [8080],
  );
  await assert.rejects(
    client.call('agent.server.stop', { agent: A, port: 5173, request_id: 'as-2' }),
    (e: RpcError) => e.code === 'not_found',
  );
});

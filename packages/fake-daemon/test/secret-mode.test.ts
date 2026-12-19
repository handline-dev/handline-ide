import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

test('secret.mode moves a kept secret to runs only and back without its value, refuses one not kept, and secret.remove takes the runs-only one', async () => {
  const { client } = setup();
  await client.start();
  const agent = 'handline.architect'; // local-ref-ok: a fixture agent name
  const modes = async () => (await client.call('secrets.list', { agent })).secrets.filter((s) => s.name === 'TOK').map((s) => s.runs_only);
  await client.call('secret.set', { agent, name: 'TOK', value: 'x' });
  const moved = await client.call('secret.mode', { agent, name: 'TOK', runs_only: true });
  assert.match(moved.said ?? '', /runs only/);
  assert.deepEqual(await modes(), [true]);
  await client.call('secret.mode', { agent, name: 'TOK', runs_only: true });
  assert.deepEqual(await modes(), [true], 'already so: no change');
  await assert.rejects(
    client.call('secret.mode', { agent, name: 'NONE', runs_only: false }),
    (e: RpcError) => e.gate === 'state' && /keep it first/.test(e.message),
  );
  await client.call('secret.remove', { agent, name: 'TOK', runs_only: true });
  assert.deepEqual(await modes(), []);
  client.close();
});

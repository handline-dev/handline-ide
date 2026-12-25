import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError } from '@handline/client';
import { setup, until } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

const entries = async (client: ReturnType<typeof setup>['client'], workspace: string) =>
  (await client.call('sandbox.always', { workspace })).entries.map((e) => `${e.kind} ${e.value}`);

test('a sandbox ask is approved once or always: always puts its entry on the workspace list, which can be read and taken off', async () => {
  const { daemon, client } = setup({ role: 'owner' });
  applySeeds(daemon, 'proposals');
  applySeeds(daemon, 'proposal-by-comment');
  await client.start();
  const ws = (await client.call('workspaces.list', {})).workspaces[0].key;
  assert.deepEqual(await entries(client, ws), ['host docs.python.org', 'write ~/.cargo']);

  const asks = (await client.call('proposal.list', {})).proposals.filter((p) => p.sandbox);
  assert.deepEqual(
    asks.map((p) => p.sandbox),
    [
      { kind: 'host', value: 'pypi.org' },
      { kind: 'command', value: 'pnpm install' },
    ],
  );
  const [pypi, pnpm] = asks;
  const decide = (p: typeof pypi, extra: object) =>
    client.call('proposal.decide', {
      proposal: p.id,
      decision: 'approve',
      subject: p.subject,
      request_id: `d${p.id}${JSON.stringify(extra)}`,
      ...extra,
    });
  await assert.rejects(decide(pypi, {}), (e: RpcError) => e.code === 'bad_request');
  await assert.rejects(decide(pypi, { grant: 'forever' }), (e: RpcError) => e.code === 'bad_request');
  await assert.rejects(
    client.call('proposal.decide', { proposal: pypi.id, decision: 'reject', grant: 'once', request_id: 'r0' }),
    (e: RpcError) => e.code === 'bad_request',
  );

  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['agents']);
  await decide(pnpm, { grant: 'once' });
  assert.deepEqual(await entries(client, ws), ['host docs.python.org', 'write ~/.cargo'], 'an Allow once is on no list');
  await decide(pypi, { grant: 'always' });
  assert.deepEqual(await entries(client, ws), ['host pypi.org', 'host docs.python.org', 'write ~/.cargo']);
  await until(() => seen.some((e) => e.type === 'sandbox.always_changed'), 'sandbox.always_changed');

  assert.equal(
    (await client.call('sandbox.always_remove', { workspace: ws, kind: 'host', value: 'pypi.org', request_id: 'x1' })).removed,
    true,
  );
  assert.equal(
    (await client.call('sandbox.always_remove', { workspace: ws, kind: 'host', value: 'pypi.org', request_id: 'x2' })).removed,
    false,
  );
  assert.deepEqual(await entries(client, ws), ['host docs.python.org', 'write ~/.cargo']);
  await assert.rejects(client.call('sandbox.always', { workspace: 'nowhere' }), (e: RpcError) => e.code === 'not_found');
  client.close();
});

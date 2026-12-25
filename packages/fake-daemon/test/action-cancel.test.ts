import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

type Client = ReturnType<typeof setup>['client'];
const gateOf = (e: RpcError) => [e.code, e.gate];
const workspace = async (client: Client) => (await client.call('workspaces.list', {})).workspaces.find((w) => w.name === 'handline')!;
const cancel = (client: Client, id: number) => client.call('action.cancel', { id, request_id: `ac-${id}-${Math.random()}` });

test('action.cancel cancels a move by its id, whose row says it is cancellable and counts; an ended one is settled', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.admin.lend({ id: 'd-mini', name: 'Mini', kind: 'mac', on: true });
  await client.call('workspace.move', { workspace: 'handline', machine: 'n-d-mini', request_id: 'ac-move' });
  const running = (await workspace(client)).last_action!;
  assert.deepEqual([running.kind, running.state, running.cancellable], ['move', 'running', true]);
  await new Promise((r) => setTimeout(r, 2700)); // the wait stage is held 2.5 s: the clone stage counts
  assert.deepEqual((await workspace(client)).last_action!.progress, { done: 0, of: 1 });
  assert.deepEqual(await cancel(client, running.id), { accepted: true });
  const after = await workspace(client);
  assert.deepEqual(
    [after.last_action?.state, after.last_action?.cancellable, after.last_action?.progress],
    ['cancelled', false, undefined],
  );
  const again = await cancel(client, running.id).catch((e: RpcError) => e);
  assert.deepEqual(gateOf(again as RpcError), ['refused', 'settled']);
  assert.deepEqual((again as RpcError).data?.settled, {
    outcome: 'cancelled',
    same: true,
    by: null,
    device: null,
    at: after.last_action?.ended_at,
  });
  client.close();
});

test('action.cancel cancels a login by its id; an id that is none is not found', async () => {
  const { client } = setup();
  await client.start();
  await client.call('account.login', { account: 'gamma', request_id: 'ac-l1' });
  const row = async () => (await client.call('accounts.list', {})).accounts.find((a) => a.name === 'gamma')!.last_action!;
  const login = await row();
  assert.deepEqual([login.kind, login.state, login.cancellable], ['login', 'running', true]);
  assert.equal((await cancel(client, login.id)).accepted, true);
  assert.deepEqual([(await row()).state, (await row()).cancellable], ['cancelled', false]);
  const none = await cancel(client, 9999).catch((e: RpcError) => e);
  assert.deepEqual([(none as RpcError).code, (none as RpcError).data?.what], ['not_found', 'action']);
  client.close();
});

test('action.cancel cancels a GitHub connection of the caller by its id', async () => {
  const { client } = setup();
  await client.start();
  await client.call('github.connect', { request_id: 'ac-g1' });
  const row = async () => (await client.call('github.list', {})).last_action!;
  const connecting = await row();
  assert.deepEqual([connecting.kind, connecting.state, connecting.cancellable], ['github', 'running', true]);
  assert.equal((await cancel(client, connecting.id)).accepted, true);
  assert.deepEqual([(await row()).state, (await row()).cancellable], ['cancelled', false]);
  client.close();
});

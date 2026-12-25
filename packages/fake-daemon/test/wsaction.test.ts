import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

const lastAction = async (client: ReturnType<typeof setup>['client']) =>
  (await client.call('workspaces.list', {})).workspaces.find((w) => w.name === 'handline')?.last_action;

test('workspace.move answers its action at once; a refusal before the first stage is a failed action; action.dismiss hides a finished one', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.admin.lend({ id: 'd-mini', name: 'Mini', kind: 'mac', on: true });
  daemon.admin.lend({ id: 'd-air', name: 'Air', kind: 'mac', on: false });
  const started = await client.call('workspace.move', { workspace: 'handline', machine: 'n-d-mini', request_id: 'mv-act' });
  assert.deepEqual([started.accepted, started.action.state, started.action.kind], [true, 'running', 'move']);
  assert.deepEqual(await lastAction(client), started.action);
  await assert.rejects(
    client.call('action.dismiss', { action: started.action.id, request_id: 'dm-run' }),
    (e: RpcError) => e.code === 'refused' && e.gate === 'state',
  );
  assert.deepEqual((await client.call('workspace.move.cancel', { workspace: 'handline', request_id: 'mv-act-cancel' })).accepted, true);
  const refusedMove = await client.call('workspace.move', { workspace: 'handline', machine: 'n-d-air', request_id: 'mv-no' });
  assert.deepEqual(
    [refusedMove.action.state, refusedMove.action.said],
    ['failed', 'Air is set to Off: handline can move there when it is back.'],
  );
  assert.equal((await lastAction(client))?.id, refusedMove.action.id);
  assert.deepEqual(await client.call('action.dismiss', { action: refusedMove.action.id, request_id: 'dm-1' }), {
    accepted: true,
    said: 'Done.',
  });
  assert.equal(await lastAction(client), undefined);
  await assert.rejects(
    client.call('action.dismiss', { action: 9999, request_id: 'dm-2' }),
    (e: RpcError) => e.code === 'not_found' && e.data?.what === 'action',
  );
  client.close();
});

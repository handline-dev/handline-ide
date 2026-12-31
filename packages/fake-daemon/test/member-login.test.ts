import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { second, setup } from '#src/helpers.ts';
import { RUNNER_NODE, SELF_NODE } from '#src/usage.ts';

test('a member logs in only on this machine, one of theirs or one shared with them and approved', async () => {
  const s = setup();
  await s.client.start();
  const member = second(s.daemon, s.net, { role: 'member', person: 'p2' });
  await member.start();
  const lend = (id: string, person?: string) => s.daemon.admin.lend({ id, name: id, kind: 'mac', person });
  lend('d-own', 'p2');
  lend('d-studio');
  lend('d-unshared');
  lend('d-pending', 'p3');
  const share = (node: string, person: string) => s.daemon.admin.shares.set({ key: 'share', node }, 'team', person);
  // Another person's share waits for an owner's approval.
  share('n-d-pending', 'p3');
  const role = (e: RpcError) => e.gate === 'role';
  await member.call('account.add', { account: 'mine', request_id: 'a1' });
  let asked = 0;
  const connect = (machine: string) => member.call('github.connect', { machine, request_id: `g${++asked}` });
  const login = (machine: string) => member.call('account.login', { account: 'mine', machine, request_id: `l${++asked}` });
  // A workspace on a machine gives no right to log in there.
  s.daemon.spaces.putOn('handline', RUNNER_NODE);
  for (const machine of ['n-d-unshared', 'n-d-pending', RUNNER_NODE]) {
    await assert.rejects(connect(machine), role, machine);
    await assert.rejects(login(machine), role, machine);
  }

  // The owner's share is in force at once.
  share(RUNNER_NODE, 'p1');
  for (const machine of [SELF_NODE, 'n-d-own', RUNNER_NODE]) {
    const started = await connect(machine);
    assert.equal(started.state, 'waiting', machine);
    await member.call('action.cancel', { id: started.action?.id ?? 0, request_id: `c${++asked}` });
  }
  assert.equal((await login(RUNNER_NODE)).state, 'waiting');
  // The fake logs in remotely on one machine alone: past the gate, the member's own other one is offline.
  await member.call('account.add', { account: 'two', request_id: 'a2' });
  await assert.rejects(
    member.call('account.login', { account: 'two', machine: 'n-d-own', request_id: 'l-own' }),
    (e: RpcError) => e.gate === 'state',
  );
  member.close();
  s.client.close();
});

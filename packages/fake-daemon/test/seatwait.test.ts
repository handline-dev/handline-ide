import { test } from 'node:test';
import assert from 'node:assert/strict';
import { GOOD_LOGIN_CODE } from '#src/accounts.ts';
import { setup } from '#src/helpers.ts';

const ARCH = 'handline.architect'; // local-ref-ok, a fake agent's key

test('a seat waits with no_account while the account added is not logged in, and again once a cancelled Add removed it, until one lands', async () => {
  const { daemon, client } = setup();
  const machine = daemon.spaces.machineOf(ARCH);
  const s = daemon.sessions.get(ARCH)!;
  s.fx.view = { ...s.fx.view, seat_wait: 'no_account', needs_login: { machine, vendor: 'claude', accounts: [] } };
  await client.start();
  const says = async () => {
    const a = await client.call('agent.get', { agent: ARCH });
    return [a.seat_wait, a.needs_login];
  };
  const { account } = await client.call('account.add', { vendor: 'claude', request_id: 'add' });
  const waiting = ['no_account', { machine, vendor: 'claude', accounts: [account] }];
  assert.deepEqual(await says(), waiting);
  const first = await client.call('account.login', { account, request_id: 'one' });
  await client.call('account.login_cancel', { login_id: first.login_id, request_id: 'cancel' });
  assert.deepEqual(await says(), ['no_account', { machine, vendor: 'claude', accounts: [] }]);
  const again = await client.call('account.add', { vendor: 'claude', request_id: 'add2' });
  assert.deepEqual(await says(), ['no_account', { machine, vendor: 'claude', accounts: [again.account] }]);
  const second = await client.call('account.login', { account: again.account, request_id: 'two' });
  await client.call('account.login_code', { login_id: second.login_id, code: GOOD_LOGIN_CODE, request_id: 'code' });
  assert.deepEqual(await says(), [null, null]);
  client.close();
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

type Login = { login_id: string; state: string; terminal: string };

test('a login answers its id and window, ends done once the person logged in there, and the account is logged in', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.accounts.loginMs = 10;
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'accounts' && seen.push(e));
  await client.subscribe(['accounts']);
  const r = (await client.call('account.login', { account: 'gamma', request_id: 'l1' })) as unknown as Login;
  assert.deepEqual([r.state, typeof r.terminal], ['waiting', 'string']);
  const again = (await client.call('account.login', { account: 'gamma', request_id: 'l1' })) as unknown as Login;
  assert.equal(again.terminal, r.terminal, 'a retry gets the same window');
  await new Promise((done) => setTimeout(done, 40));
  const states = seen.map((e) => (e.data as { login: { state: string } }).login.state);
  assert.deepEqual(states, ['waiting', 'done']);
  assert.equal(daemon.accounts.list().accounts.find((a) => a.name === 'gamma')?.login_state, 'ok');
  client.close();
});

test('a login on another machine opens its window there; a second login is refused while one waits; cancel is idempotent', async () => {
  const { client, daemon } = setup();
  await client.start();
  const first = (await client.call('account.login', { account: 'gamma', machine: 'n2', request_id: 'm1' })) as unknown as Login;
  assert.match(first.terminal, /^n2:/);
  const row = () => daemon.accounts.list().accounts.find((a) => a.name === 'gamma')!;
  assert.deepEqual([row().login?.machine, row().login?.terminal], ['n2', first.terminal]);
  const again = await client.call('account.login', { account: 'gamma', request_id: 'm2' }).catch((e: RpcError) => e);
  assert.equal((again as RpcError).data?.gate, 'state');
  await client.call('account.login_cancel', { login_id: first.login_id, request_id: 'm3' });
  await client.call('account.login_cancel', { login_id: first.login_id, request_id: 'm4' });
  assert.deepEqual([row().login?.state, row().login?.terminal], ['cancelled', undefined]);
  const empty = await client.call('account.login', { account: 'gamma', machine: '', request_id: 'm5' }).catch((e: RpcError) => e);
  assert.equal((empty as RpcError).code, 'bad_request');
  client.close();
});

test('account.add registers an account that needs a login, and refuses a used name, a bad name and an unknown vendor', async () => {
  const { client, daemon } = setup();
  await client.start();
  const r = await client.call('account.add', { account: 'delta', request_id: 'a1' });
  assert.equal(r.account, 'delta');
  assert.equal(daemon.accounts.list().accounts.find((a) => a.name === 'delta')?.login_state, 'needs_login');
  const used = await client.call('account.add', { account: 'delta', request_id: 'a2' }).catch((e: RpcError) => e);
  assert.equal((used as RpcError).data?.gate, 'state');
  for (const [params, field] of [
    [{ account: 'a/b' }, 'account'],
    [{ account: '.x' }, 'account'],
    [{ account: 'epsilon', vendor: 'nosuch' }, 'vendor'],
  ] as const) {
    const e = (await client.call('account.add', { ...params, request_id: `b-${field}` }).catch((x: RpcError) => x)) as RpcError;
    assert.deepEqual([e.code, e.data?.field], ['bad_request', field]);
  }
  assert.equal(
    daemon.accounts.list().accounts.some((a) => a.name === 'epsilon'),
    false,
  );
  client.close();
});

test('daemon.status lists every vendor with whether it is installed and its fix', async () => {
  const { client } = setup();
  await client.start();
  const vendors = (await client.call('daemon.status', {})).vendors as { vendor: string; installed: boolean; fix: string }[];
  assert.deepEqual(
    vendors.map((v) => [v.vendor, v.installed]),
    [
      ['claude', true],
      ['codex', false],
    ],
  );
  client.close();
});

test('a login of a removed account never ends done', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.accounts.add({ name: 'cx', vendor: 'codex', login_state: 'needs_login' });
  daemon.accounts.loginMs = 10;
  await client.call('account.login', { account: 'cx', request_id: 'd1' });
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'accounts' && seen.push(e));
  await client.subscribe(['accounts']);
  await client.call('account.remove', { account: 'cx', confirm: 'cx', request_id: 'd2' });
  await new Promise((done) => setTimeout(done, 40));
  assert.equal(
    daemon.accounts.list().accounts.find((a) => a.name === 'cx'),
    undefined,
  );
  assert.deepEqual(seen, [], 'nothing is said of an account that is gone');
  client.close();
});

test('codex is a missing tool only while it is not installed and an account uses it', async () => {
  const { client, daemon } = setup();
  await client.start();
  const missing = async () => ((await client.call('daemon.status', {})).missing_tools ?? []) as { tool: string }[];
  assert.deepEqual(await missing(), []);
  daemon.accounts.add({ name: 'cx', vendor: 'codex', login_state: 'needs_login' });
  assert.deepEqual(
    (await missing()).map((m) => m.tool),
    ['codex'],
  );
  daemon.admin.vendors.find((v) => v.vendor === 'codex')!.installed = true;
  assert.deepEqual(await missing(), []);
  client.close();
});

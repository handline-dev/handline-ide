import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { second, setup } from '#src/helpers.ts';

const AGENT = 'handline.architect'; // local-ref-ok: the fake's seeded agents

test("a member works with another person's agent through a seat of their own, and hires on no machine here", async () => {
  const s = setup();
  await s.client.start();
  const member = second(s.daemon, s.net, { role: 'member' });
  await member.start();
  const said = await member.call('chat.send', { agent: AGENT, body: 'hi', request_id: 'm1' });
  assert.equal(said.accepted, true);
  await member.call('prompt.list', { agent: AGENT });
  await member.call('agent.jobs', { agent: AGENT });
  await member.call('screen.attach', { agent: AGENT, source: 'browser' });
  const brief = await member.call('chat.send', { agent: AGENT, body: 'build it', task: { title: 'a task' }, request_id: 'm2' });
  assert.equal(brief.accepted, true);
  await assert.rejects(
    member.call('agent.create', { name: 'x', workspace: 'handline', request_id: 'm3' }),
    (e: { gate?: string }) => e.gate === 'role',
  );
  member.close();
  s.client.close();
});

test("a member adds an account and logs it in, and is refused another person's account", async () => {
  const s = setup();
  await s.client.start();
  const member = second(s.daemon, s.net, { role: 'member' });
  await member.start();
  const role = (e: RpcError) => e.gate === 'role';
  const added = await member.call('account.add', { account: 'mine', request_id: 'a1' });
  assert.equal(added.accepted, true);
  const login = await member.call('account.login', { account: 'mine', request_id: 'l1' });
  assert.equal(login.state, 'waiting');
  await assert.rejects(member.call('account.login', { account: 'alpha', request_id: 'l2' }), role);
  const { accounts } = await member.call('accounts.list', {});
  const mine = accounts.find((a) => a.name === 'mine')!;
  const alpha = accounts.find((a) => a.name === 'alpha')!;
  assert.ok('email' in mine && !('email' in alpha), 'a member sees the email of their own accounts only');
  assert.ok(alpha.person, 'each account names the person it is kept for');
  await assert.rejects(member.call('account.remove', { account: 'alpha', confirm: 'alpha', request_id: 'r1' }), role);
  await member.call('account.login_cancel', { login_id: login.login_id, request_id: 'c1' });
  const after = await member.call('accounts.list', {});
  assert.ok(!after.accounts.some((a) => a.name === 'mine'), 'a cancelled Add leaves no account');
  member.close();
  s.client.close();
});

test("a member connection reads no account on the owner's row while the main is signed in", async () => {
  const s = setup();
  await s.client.start();
  await s.client.call('signin.start', { code: 'ok' });
  const member = second(s.daemon, s.net, { role: 'member' });
  await member.start();
  const accounts = async (c: typeof member) =>
    (await c.call('people.list', {})).people.flatMap((p) => (p.account ? [[p.key, p.account.email]] : []));
  assert.deepEqual(await accounts(s.client), [['human', 'owner@example.com']]);
  assert.deepEqual(await accounts(member), []);
  member.close();
  s.client.close();
});

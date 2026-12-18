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
  member.close();
  s.client.close();
});

test("a member sees each account's person and only their own emails, removes only their own, and a cancelled Add leaves no account", async () => {
  const s = setup();
  await s.client.start();
  const member = second(s.daemon, s.net, { role: 'member' });
  await member.start();
  const role = (e: RpcError) => e.gate === 'role';
  await member.call('account.add', { account: 'mine', request_id: 'a1' });
  type Row = { name: string; email?: string | null; person: { key: string } | null };
  const rows = async () => (await member.call('accounts.list', {})).accounts as Row[];
  const listed = await rows();
  assert.ok(listed.every((a) => a.person !== null));
  assert.deepEqual(
    listed.filter((a) => 'email' in a).map((a) => a.name),
    ['mine'],
  );
  await assert.rejects(member.call('account.remove', { account: 'alpha', confirm: 'alpha', request_id: 'r1' }), role);
  await member.call('account.remove', { account: 'mine', confirm: 'mine', request_id: 'r2' });
  assert.ok(!(await rows()).some((a) => a.name === 'mine'));
  await member.call('account.add', { account: 'later', request_id: 'a2' });
  const login = await member.call('account.login', { account: 'later', request_id: 'l1' });
  const cancelled = await member.call('account.login_cancel', { login_id: login.login_id, request_id: 'c1' });
  assert.equal(cancelled.account_removed, 'later');
  assert.ok(!(await rows()).some((a) => a.name === 'later'));
  member.close();
  s.client.close();
});

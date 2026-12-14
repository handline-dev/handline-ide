import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { second, setup } from '#src/helpers.ts';

const AGENT = 'handline.architect'; // local-ref-ok: the fake's seeded agents

test("a member is refused another person's agent's session (gate owner), and a message that opens a task still reaches it", async () => {
  const s = setup();
  await s.client.start();
  const member = second(s.daemon, s.net, { role: 'member' });
  await member.start();
  const owner = (e: RpcError) => e.gate === 'owner';
  await assert.rejects(member.call('chat.send', { agent: AGENT, body: 'hi', request_id: 'm1' }), owner);
  await assert.rejects(member.call('terminal.open', { agent: AGENT }), owner);
  await assert.rejects(member.call('prompt.list', { agent: AGENT }), owner);
  await assert.rejects(member.call('session.stop', { agent: AGENT, mode: 'close', request_id: 'm3' }), owner);
  await assert.rejects(member.call('agent.open_terminal', { agent: AGENT, request_id: 'm4' }), owner);
  await assert.rejects(member.call('agent.jobs', { agent: AGENT }), owner);
  await assert.rejects(member.call('screen.attach', { agent: AGENT, source: 'browser' }), owner);
  await assert.rejects(member.call('screen.take', { agent: AGENT, source: 'browser', request_id: 'm5' }), owner);
  const brief = await member.call('chat.send', { agent: AGENT, body: 'build it', task: { title: 'a task' }, request_id: 'm2' });
  assert.equal(brief.accepted, true);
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

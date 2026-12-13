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
  const brief = await member.call('chat.send', { agent: AGENT, body: 'build it', task: { title: 'a task' }, request_id: 'm2' });
  assert.equal(brief.accepted, true);
  member.close();
  s.client.close();
});

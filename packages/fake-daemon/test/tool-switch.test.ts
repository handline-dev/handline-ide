import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { AGENTS } from '#src/fixtures.ts';
import { setup } from '#src/helpers.ts';

const AGENT = AGENTS[0].name;

test('a model of another tool moves the agent to it only once an account of that tool is logged in', async () => {
  const { client, daemon } = setup();
  await client.start();
  const o = await client.call('agent.options', { agent: AGENT });
  assert.ok(o.tool_models.some((m) => m.tool === 'codex' && m.short));
  assert.deepEqual(o.tools, ['claude']);
  const set = (value: string, id: string) => client.call('setting.set', { key: 'model', agent: AGENT, value, request_id: id });
  await assert.rejects(set('gpt-6-luna', 't1'), (e: RpcError) => e.code === 'refused' && /Codex has no account/.test(e.message));
  await assert.rejects(set('llama-9', 't2'), (e: RpcError) => /not one Claude Code or Codex offers/.test(e.message));
  daemon.accounts.add({ name: 'cx', vendor: 'codex' });
  assert.deepEqual((await client.call('agent.options', { agent: AGENT })).tools, ['claude', 'codex']);
  await set('gpt-6-luna', 't3');
  assert.equal(daemon.sessions.get(AGENT)?.settings.vendor, 'codex');
  assert.deepEqual((await client.call('agent.options', { agent: AGENT })).tools, ['codex', 'claude']);
  client.close();
});

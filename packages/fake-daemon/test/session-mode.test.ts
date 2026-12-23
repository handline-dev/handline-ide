import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

const AUD = 'handline.auditor';

test('agent.get reads session_mode as following its workspace, setting.set takes chat and terminal, and refuses any other mode', async () => {
  const { client } = setup();
  await client.start();
  const mode = async () => (await client.call('agent.get', { agent: AUD })).settings?.session_mode;
  assert.equal(await mode(), '');
  assert.equal((await client.call('agent.get', { agent: AUD })).settings?.session_mode_in_force, 'chat');
  await client.call('setting.set', { key: 'session_mode', agent: AUD, value: 'chat', request_id: 'm1' });
  assert.equal(await mode(), 'chat');
  await client.call('setting.set', { key: 'session_mode', agent: AUD, value: 'terminal', request_id: 'm2' });
  assert.equal(await mode(), 'terminal');
  await assert.rejects(
    client.call('setting.set', { key: 'session_mode', agent: AUD, value: 'headless', request_id: 'm3' }),
    (e: RpcError) => e.code === 'bad_request',
  );
  client.close();
});

test('setting.set takes a workspace\'s session_mode and lists it, refuses any other mode, and an agent whose own mode is "" follows it', async () => {
  const { client } = setup();
  await client.start();
  const ws = async () => (await client.call('workspaces.list', {})).workspaces.find((w) => w.name === 'handline');
  const inForce = async () => (await client.call('agent.get', { agent: AUD })).settings?.session_mode_in_force;
  assert.equal((await ws())?.session_mode, 'chat');
  await client.call('setting.set', { key: 'session_mode', workspace: 'handline', value: 'terminal', request_id: 'w1' });
  assert.equal((await ws())?.session_mode, 'terminal');
  assert.equal(await inForce(), 'terminal');
  await client.call('setting.set', { key: 'session_mode', agent: AUD, value: 'chat', request_id: 'w2' });
  assert.equal(await inForce(), 'chat');
  await assert.rejects(
    client.call('setting.set', { key: 'session_mode', workspace: 'handline', value: 'headless', request_id: 'w3' }),
    (e: RpcError) => e.code === 'bad_request' && e.data?.field === 'value',
  );
  assert.equal((await ws())?.session_mode, 'terminal');
  client.close();
});

test('agents.list and agent.get say how the open session runs now: chat, null once closed', async () => {
  const { client } = setup();
  await client.start();
  const now = async () => {
    const row = (await client.call('agents.list', {})).agents.find((a) => a.key === AUD);
    return [row?.session_mode_now, (await client.call('agent.get', { agent: AUD })).session_mode_now];
  };
  assert.deepEqual(await now(), ['chat', 'chat']);
  await client.call('session.stop', { agent: AUD, mode: 'close', request_id: 'n2' });
  assert.deepEqual(await now(), [null, null]);
  client.close();
});

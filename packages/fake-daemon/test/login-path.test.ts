import { test } from 'node:test';
import assert from 'node:assert/strict';
import { second, setup } from '#src/helpers.ts';

test('login PATH merges absolute folders and rejects invalid input', async () => {
  const s = setup();
  await s.client.start();
  assert.deepEqual(await s.client.call('daemon.login_path', { path: '/one:relative:/two:/one' }), { changed: true });
  assert.deepEqual(await s.client.call('daemon.login_path', { path: '/one:/two' }), { changed: false });
  assert.deepEqual(await s.client.call('daemon.login_path', { path: '/two' }), { changed: true });
  await assert.rejects(s.client.call('daemon.login_path', { path: 'relative' }));
  await assert.rejects(s.client.call('daemon.login_path', { path: '/a'.repeat(16385) }));
  const agent = second(s.daemon, s.net, { role: 'agent' });
  await agent.start();
  await assert.rejects(agent.call('daemon.login_path', { path: '/other' }));
  agent.close();
  s.client.close();
});

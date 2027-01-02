import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

const ARCH = 'handline.architect'; // local-ref-ok, a fake agent's key

test('a model changed under a running session waits, goes now or is cancelled', async () => {
  const s = setup();
  await s.client.start();
  s.daemon.chat.setTurn(ARCH, { running: true });
  const session = s.daemon.sessions.get(ARCH);
  assert.ok(session);
  session.state = 'running';
  const was = session.fx.model;
  const switching = () => session.fx.view?.setting_switch;

  await s.client.call('setting.set', { agent: ARCH, key: 'model', value: 'haiku' });
  assert.equal(switching()?.step, 'waiting');
  assert.equal(switching()?.model, 'haiku');
  await s.client.call('agent.move_cancel', { agent: ARCH });
  assert.equal(switching(), null);
  assert.equal(session.fx.model, was);

  await s.client.call('setting.set', { agent: ARCH, key: 'model', value: 'haiku' });
  await s.client.call('agent.move_now', { agent: ARCH });
  assert.equal(switching()?.step, 'stopping');
  await assert.rejects(s.client.call('agent.move_cancel', { agent: ARCH }), (e: RpcError) => e.data?.gate === 'state');

  session.fx.view = { ...session.fx.view, setting_switch: { step: 'failed', since: s.daemon.iso(), action: 9001, why: 'no' } };
  await s.client.call('action.dismiss', { action: 9001 });
  assert.equal(switching(), null);
});

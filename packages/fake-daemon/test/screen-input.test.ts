import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError, type ScreenInput, type ScreenSource } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('screen.input takes a button or a rotate on a device only and a nav on a page only', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'screen-view');
  const ARCH = daemon.screens.busy!.agent;
  await client.start();
  const input = (source: ScreenSource, event: ScreenInput, id: string) =>
    client.call('screen.input', { agent: ARCH, source, event, request_id: id });
  for (const [n, event] of (
    [
      { kind: 'button', name: 'home' },
      { kind: 'rotate', to: 'left' },
    ] as ScreenInput[]
  ).entries()) {
    await assert.rejects(
      input('browser', event, `si-${n}`),
      (e: RpcError) =>
        e.code === 'bad_request' &&
        e.message === 'a page has no buttons to press or turn' &&
        (e.data as { field?: string }).field === 'event',
    );
    assert.equal(((await input('sim', event, `si-d${n}`)) as { said: string }).said, 'sent');
  }
  assert.equal(((await input('browser', { kind: 'text', text: 'hi' }, 'si-t')) as { said: string }).said, 'sent');
  assert.equal(((await input('browser', { kind: 'nav', go: 'back' }, 'si-n')) as { said: string }).said, 'sent');
  await assert.rejects(
    input('sim', { kind: 'nav', go: 'back' }, 'si-dn'),
    (e: RpcError) => (e.data as { gate?: string }).gate === 'unsupported',
  );
  client.close();
});

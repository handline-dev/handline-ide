import assert from 'node:assert/strict';
import { test } from 'node:test';
import { setup } from '#src/helpers.ts';
import { APPROVE_MS } from '#src/signin.ts';

test('signin.cancel stops the pending code, wakes status, and replays without cancelling a new code', async (t) => {
  const { client } = setup();
  t.after(() => client.close());
  await client.start();
  t.mock.timers.enable({ apis: ['setTimeout'] });

  assert.ok((await client.call('signin.start', { request_id: 'start-first' })).pending);
  const waiting = client.call('signin.status', { wait_s: 60 });
  const cancel = (request_id: string) => client.call('signin.cancel', { request_id });
  assert.deepEqual(await cancel('cancel-first'), { accepted: true });
  const status = await waiting;
  assert.equal(status.pending, null);
  assert.equal(status.signed_in, false);
  t.mock.timers.tick(APPROVE_MS);
  assert.equal((await client.call('signin.status', {})).signed_in, false);

  assert.ok((await client.call('signin.start', { request_id: 'start-second' })).pending);
  assert.deepEqual(await cancel('cancel-first'), { accepted: true, replayed: true });
  assert.ok((await client.call('signin.status', {})).pending);
  assert.deepEqual(await cancel('cancel-second'), { accepted: true });

  const session = await client.call('signin.start', { request_id: 'browser', code: 'browser-code' });
  assert.equal(session.signed_in, true);
  assert.deepEqual(await cancel('no-pending'), { accepted: false });
  assert.deepEqual(await client.call('signin.status', {}), session);
});

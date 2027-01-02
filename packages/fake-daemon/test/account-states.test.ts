import assert from 'node:assert/strict';
import { test } from 'node:test';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

async function seeded(t: { after(f: () => void): void }, seed: string) {
  const s = setup();
  t.after(() => s.client.close());
  applySeeds(s.daemon, seed);
  await s.client.start();
  return s;
}
const warned = async (client: Awaited<ReturnType<typeof seeded>>['client']) =>
  (await client.call('requests.view', {})).alerts.flatMap((r) => (r.warning ? [[r.id, r.title, r.warning.reason]] : []));

test('each sign-in seed answers its state and reason, and only a refused one warns', async (t) => {
  const want = {
    'signin-signed-in': ['signed_in', null, true],
    'signin-waiting': ['waiting', null, false],
    'signin-ended': ['refused', 'ended', true],
    'signin-suspended': ['refused', 'suspended', true],
    'signin-waiting-ended': ['waiting', 'ended', false],
    'signin-signing-out': ['signing_out', null, false],
  } as const;
  for (const [seed, [state, reason, signedIn]] of Object.entries(want)) {
    const { client } = await seeded(t, seed);
    const st = await client.call('signin.status', {});
    assert.deepEqual([st.state, st.reason, st.signed_in], [state, reason, signedIn], seed);
    assert.equal((await warned(client)).length, reason ? 1 : 0, seed);
  }
});

test('a refused sign-in comes back after a cancel, ends with a new sign-in, and a suspended or leaving one takes none', async (t) => {
  const { client } = await seeded(t, 'signin-waiting-ended');
  await client.call('signin.cancel', { request_id: 'cancel' });
  assert.equal((await client.call('signin.status', {})).state, 'refused');
  assert.deepEqual(await warned(client), [['signin', 'Handline sign-in ended', 'ended']]);
  assert.equal((await client.call('signin.start', { request_id: 'again', code: 'browser-code' })).state, 'signed_in');
  assert.deepEqual(await warned(client), []);

  for (const [seed, reason] of [
    ['signin-suspended', /^suspended/],
    ['signin-signing-out', /^signing_out/],
  ] as const) {
    const other = await seeded(t, seed);
    await assert.rejects(other.client.call('signin.start', { request_id: 'no' }), { code: 'refused', message: reason });
  }
});

test('github seeds: each row says its state, a refused one warns until a login ends well', async (t) => {
  for (const [seed, state, reason, warnings] of [
    ['github-refused', 'refused', 'ended', 1],
    ['github-connecting', 'connecting', null, 0],
    ['github-connecting-refused', 'connecting', 'ended', 1],
    ['github-disconnecting', 'disconnecting', null, 0],
  ] as const) {
    const { client } = await seeded(t, seed);
    const [row] = (await client.call('github.list', {})).connections;
    assert.deepEqual([row.state, row.reason], [state, reason], seed);
    assert.equal((await warned(client)).length, warnings, seed);
  }
});

test('github.disconnect on an offline device is kept as disconnecting, and a connect there is refused', async (t) => {
  const { client } = await seeded(t, 'github-disconnecting');
  await assert.rejects(client.call('github.disconnect', { login: 'octo-fake', machine: 'n-d-away', request_id: 'again' }), {
    code: 'not_found',
  });
  const { connections } = await client.call('github.list', {});
  assert.deepEqual(
    connections.map((c) => c.state),
    ['disconnecting'],
  );
  await assert.rejects(client.call('github.connect', { machine: 'n-d-away', request_id: 'on' }), /cannot start in this state/);
});

test('a dismissed sign-in warning comes back when the sign-in is refused again', async (t) => {
  const { client, daemon } = await seeded(t, 'signin-ended');
  await client.call('warning.dismiss', { id: 'signin', request_id: 'dismiss' });
  assert.deepEqual(await warned(client), []);
  await new Promise((done) => setTimeout(done, 5)); // a later refusal has its own time
  daemon.pairing.signin.refuse('ended');
  assert.equal((await warned(client)).length, 1);
});

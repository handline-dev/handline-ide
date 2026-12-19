import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('a secret ask is answered with its values: a missing one is refused, an approve too, and the save keeps them and approves it', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'proposal-secret-asks');
  await client.start();
  const list = async () => (await client.call('proposal.list', {})).proposals;
  const [ask, partly] = await list();
  assert.deepEqual(
    partly.secret?.names.map((n) => [n.name, !!n.kept_at]),
    [
      ['OPENAI_API_KEY', true],
      ['RUNWARE_API_KEY', true],
      ['SENTRY_DSN', false],
    ],
  );
  const save = (values: Record<string, string>) => client.call('proposal.secret_save', { proposal: ask.id, subject: ask.subject, values });
  await assert.rejects(
    save({ ASC_KEY_P8: 'pem', ASC_KEY_ID: 'id' }),
    (e: RpcError) => e.code === 'bad_request' && /ASC_ISSUER_ID/.test(e.message),
  );
  await assert.rejects(save({ OTHER: 'x' }), (e: RpcError) => e.code === 'bad_request' && /not asked/.test(e.message));
  await assert.rejects(
    client.call('proposal.decide', { proposal: ask.id, decision: 'approve', subject: ask.subject }),
    (e: RpcError) => e.gate === 'state',
  );
  await save({ ASC_KEY_P8: 'pem', ASC_KEY_ID: 'id', ASC_ISSUER_ID: 'issuer' });
  const now = (await list()).find((p) => p.id === ask.id);
  assert.equal(now?.state, 'approved');
  assert.ok(now?.secret?.names.every((n) => n.kept_at));
  await assert.rejects(save({ ASC_KEY_ID: 'again' }), (e: RpcError) => e.gate === 'proposal_settled');
  await client.call('proposal.secret_save', {
    proposal: partly.id,
    subject: partly.subject,
    values: { OPENAI_API_KEY: '', SENTRY_DSN: 'dsn' },
  });
  assert.equal((await list()).find((p) => p.id === partly.id)?.state, 'approved', 'an empty value leaves the kept one');
  client.close();
});

test('secret.set keeps one secret per name: the same name in the other mode goes', async () => {
  const { client } = setup();
  await client.start();
  const agent = 'handline.architect'; // local-ref-ok: a fixture agent name
  await client.call('secret.set', { agent, name: 'ASC_KEY_ID', value: 'a' });
  await client.call('secret.set', { agent, name: 'ASC_KEY_ID', value: 'b', runs_only: true });
  const { secrets } = await client.call('secrets.list', { agent });
  assert.deepEqual(
    secrets.filter((s) => s.name === 'ASC_KEY_ID').map((s) => s.runs_only),
    [true],
  );
  client.close();
});

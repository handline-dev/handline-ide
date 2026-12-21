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
  const [ask, partly] = (await list()).filter((p) => p.kind === 'secret');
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

test('a mixed ask shows each change and its save adds, moves and deletes as the daemon does', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'proposal-secret-asks');
  await client.start();
  const agent = 'handline.architect'; // local-ref-ok: a fixture agent name
  const ask = (await client.call('proposal.list', {})).proposals.find((p) => p.id === 925)!;
  assert.deepEqual(
    ask.secret?.names.map((n) => [n.name, n.op, n.runs_only, n.from_runs_only, !!n.kept_at]),
    [
      ['OPENAI_API_KEY', 'add', false, undefined, false],
      ['SENTRY_DSN', 'mode', true, false, true],
      ['NPM_TOKEN', 'mode', false, true, true],
      ['GITHUB_TOKEN', 'remove', false, undefined, true],
    ],
  );
  const save = (values: Record<string, string>) => client.call('proposal.secret_save', { proposal: ask.id, subject: ask.subject, values });
  await assert.rejects(
    save({ SENTRY_DSN: 'x', OPENAI_API_KEY: 'k' }),
    (e: RpcError) => e.code === 'bad_request' && /not asked/.test(e.message),
  );
  await assert.rejects(save({}), (e: RpcError) => e.code === 'bad_request' && /OPENAI_API_KEY/.test(e.message));
  const done = await save({ OPENAI_API_KEY: 'k' });
  assert.equal(
    done.said,
    'saved: OPENAI_API_KEY (in your next session); moved to runs only: SENTRY_DSN; moved to your sessions: NPM_TOKEN (in your next session); deleted: GITHUB_TOKEN',
  );
  const { secrets } = await client.call('secrets.list', { agent });
  assert.deepEqual(secrets.map((s) => [s.name, s.runs_only]).sort(), [
    ['NPM_TOKEN', false],
    ['OPENAI_API_KEY', false],
    ['SENTRY_DSN', true],
  ]);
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

test('an ask that only moves and deletes kept secrets is answered by an Allow, as the daemon does', async () => {
  const { client, daemon } = setup();
  await client.start();
  const agent = 'handline.architect'; // local-ref-ok: a fixture agent name
  await client.call('secret.set', { agent, name: 'MOVE', value: 'm' });
  await client.call('secret.set', { agent, name: 'OLD', value: 'o' });
  daemon.script.proposals.raise({
    id: 930,
    kind: 'secret',
    agent,
    title: `secrets for <@${agent}>`,
    diff: `move MOVE of <@${agent}> to runs only\ndelete OLD of <@${agent}>`,
    secret: {
      scope: 'agent',
      names: [
        { name: 'MOVE', op: 'mode', file: false, runs_only: true, from_runs_only: false },
        { name: 'OLD', op: 'remove', file: false, runs_only: false },
      ],
    },
    reason: 'Only the runs need them.',
    requested_by: agent,
  });
  const ask = (await client.call('proposal.list', {})).proposals.find((p) => p.id === 930)!;
  const done = await client.call('proposal.decide', { proposal: ask.id, decision: 'approve', subject: ask.subject });
  assert.equal(done.said, 'moved to runs only: MOVE; deleted: OLD');
  const { secrets } = await client.call('secrets.list', { agent });
  assert.deepEqual(
    secrets.map((s) => [s.name, s.runs_only]),
    [['MOVE', true]],
  );
  client.close();
});

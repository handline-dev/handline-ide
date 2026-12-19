import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('proposal.decide refuses an approve without the subject proposal.list showed, as the daemon does, and takes a reject with no note', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'proposals');
  await client.start();
  const { proposals } = await client.call('proposal.list', {});
  const [a, b] = proposals;
  await assert.rejects(
    client.call('proposal.decide', { proposal: a.id, decision: 'approve' }),
    (e: RpcError) => e.code === 'bad_request' && /names the subject/.test(e.message),
  );
  await assert.rejects(
    client.call('proposal.decide', { proposal: a.id, decision: 'approve', subject: 'stale' }),
    (e: RpcError) => e.gate === 'proposal_changed',
  );
  await client.call('proposal.decide', { proposal: a.id, decision: 'approve', subject: a.subject });
  await client.call('proposal.decide', { proposal: b.id, decision: 'reject' });
  const now = (await client.call('proposal.list', {})).proposals;
  assert.equal(now.find((p) => p.id === a.id)?.state, 'approved');
  assert.equal(now.find((p) => p.id === b.id)?.state, 'rejected');
  client.close();
});

test('the proposal-context seed lists a context change with its file before and after, and a bundle with a change per step', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'proposal-context');
  await client.start();
  const { proposals } = await client.call('proposal.list', {});
  const [ctx, bundle] = proposals;
  const role = ctx.changes![0];
  assert.equal(role.file, 'role');
  assert.ok(role.before && role.after && role.before !== role.after);
  assert.deepEqual(
    bundle.changes!.map((c) => c.kind),
    ['settings', 'context'],
  );
  client.close();
});

test('an approve whose apply fails is refused with its sentence and leaves the proposal open with it; worktrees answers only retired agents', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'proposal-bundles');
  await client.start();
  const p = (await client.call('proposal.list', {})).proposals.find((x) => x.id === 931)!;
  const approve = (worktrees: Record<string, 'save' | 'force'>) =>
    client.call('proposal.decide', { proposal: p.id, decision: 'approve', subject: p.subject, worktrees });
  await assert.rejects(approve({ harbor: 'save' }), (e: RpcError) => e.code === 'bad_request');
  await assert.rejects(approve({ kit: 'keep' as 'save' }), (e: RpcError) => e.code === 'bad_request');
  await assert.rejects(approve({ kit: 'save' }), (e: RpcError) => e.code === 'refused' && !e.gate && /step 4 of 7/.test(e.message));
  const now = (await client.call('proposal.list', {})).proposals.find((x) => x.id === 931)!;
  assert.equal(now.state, 'open');
  assert.match(now.error ?? '', /has unmerged work/);
  assert.equal(now.settled, null);
  client.close();
});

test('a run naming secrets not kept for its runs lists them and refuses an approve, as the daemon does, until each is kept for runs only', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'proposal-secrets');
  await client.start();
  const read = async () => (await client.call('proposal.list', {})).proposals.find((x) => x.id === 915)!;
  const p = await read();
  assert.deepEqual(p.run?.not_kept, ['ASC_KEY_ID', 'ASC_KEY_P8']);
  const approve = () => client.call('proposal.decide', { proposal: p.id, decision: 'approve', subject: p.subject });
  await assert.rejects(
    approve(),
    (e: RpcError) =>
      e.code === 'refused' &&
      e.message ===
        'proposal 915 waits for secrets not kept for the runs of <@handline.architect>: ASC_KEY_ID, ASC_KEY_P8; keep each in the app as a secret for runs only', // local-ref-ok: a fixture agent name
  );
  const set = (name: string, { runs_only }: { runs_only: boolean }) =>
    client.call('secret.set', { agent: p.agent, name, value: 'v', runs_only, request_id: `${name}${runs_only}` });
  await set('ASC_KEY_P8', { runs_only: true });
  await set('ASC_KEY_ID', { runs_only: false }); // kept for sessions is not kept for runs
  assert.deepEqual((await read()).run?.not_kept, ['ASC_KEY_ID']);
  await assert.rejects(approve(), (e: RpcError) => e.code === 'refused' && /: ASC_KEY_ID;/.test(e.message));
  await set('ASC_KEY_ID', { runs_only: true });
  assert.equal((await read()).run?.not_kept, undefined);
  await approve();
  const ran = await read();
  assert.equal(ran.state, 'approved');
  assert.equal(ran.run?.state, 'running');
  client.close();
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import type { AgentRef, Event, ForYouOpened, Notice } from '@handline/contract';
import { AGENTS } from '#src/fixtures.ts';
import { applySeeds } from '#src/seeds.ts';
import { second, setup, until } from '#src/helpers.ts';

test('proposal.decide refuses an approve without the subject proposal.list showed, as the daemon does, and takes a reject with no note', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'proposals');
  await client.start();
  const { proposals } = await client.call('proposal.list', {});
  const [a, b] = proposals.filter((p) => p.kind !== 'run');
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

test('proposal notices identify the listed subject for a command and omit it when approval needs details', async (t) => {
  const { client, daemon } = setup();
  t.after(() => client.close());
  applySeeds(daemon, 'proposal-context,proposal-secret-asks');
  await client.start();
  const { proposals } = await client.call('proposal.list', {});
  const notices = new Map(
    daemon.log
      .after(0)!
      .filter((event) => event.type === 'for_you.opened' && event.data.notice)
      .map((event) => [String((event.data.notice as Notice).id), event.data as ForYouOpened] as const),
  );
  const command = proposals.find((p) => p.kind === 'run')!;
  const opened = notices.get(`proposal:${command.id}`)!;
  const notice = opened.notice!;
  assert.equal(opened.item.id, String(command.id));
  assert.equal(opened.count, 1);
  assert.equal(notice.subject, command.subject);
  const beforeApproval = daemon.log.head;
  await client.call('proposal.decide', { proposal: command.id, decision: 'approve', subject: notice.subject });
  assert.ok(daemon.log.after(beforeApproval)!.some((event) => event.type === 'for_you.closed' && event.data.withdraw === notice.id));
  for (const kind of ['context', 'bundle', 'secret']) {
    const proposal = proposals.find((p) => p.kind === kind)!;
    const restricted = notices.get(`proposal:${proposal.id}`)!.notice!;
    assert.equal(restricted.kind, 'allow');
    assert.equal(Object.hasOwn(restricted, 'subject'), false, kind);
  }
});

test('the proposal-context seed lists a context change with its file before and after, and a bundle with a change per step', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'proposal-context');
  await client.start();
  const { proposals } = await client.call('proposal.list', {});
  const [ctx, bundle] = proposals.filter((p) => p.kind === 'context' || p.kind === 'bundle');
  const role = ctx.changes![0];
  assert.equal(role.file, 'role');
  assert.ok(role.before && role.after && role.before !== role.after);
  assert.deepEqual(
    bundle.changes!.map((c) => c.kind),
    ['settings', 'context'],
  );
  client.close();
});

test('decided context changes keep the text in force at the time', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'proposal-context');
  await client.start();
  const list = async () => (await client.call('proposal.list', {})).proposals;
  const first = (await list()).find((p) => p.kind === 'context')!;
  const role = first.changes![0];
  const rejected = daemon.script.proposals.raise({
    id: 920,
    kind: 'context',
    agent: role.agent,
    title: first.title,
    diff: first.diff,
    changes: [{ ...role, after: 'Rejected role' }],
  });
  await client.call('proposal.decide', { proposal: first.id, decision: 'approve', subject: first.subject });
  await client.call('proposal.decide', { proposal: rejected.id, decision: 'reject' });
  await client.call('agent.context.set', { agent: role.agent as AgentRef, role: 'Later role' });
  const decided = await list();
  assert.equal(decided.find((p) => p.id === first.id)?.changes?.[0].before, role.before);
  assert.equal(decided.find((p) => p.id === rejected.id)?.changes?.[0].before, role.after);
  client.close();
});

test('open and rejected rules proposals omit the previous text for an absent agent in a workspace with rules', async (t) => {
  const { client, daemon } = setup();
  t.after(() => client.close());
  applySeeds(daemon, 'proposal-context');
  await client.start();
  const list = async () => (await client.call('proposal.list', {})).proposals;
  const seed = (await list()).find((p) => p.kind === 'context')!;
  const agent = seed.changes![0].agent;
  const raiseRules = (id: number, target: string, after: string) => {
    const diff = `replace rules of ${target}`;
    return daemon.script.proposals.raise({
      id,
      kind: 'context',
      agent: target,
      title: diff,
      diff,
      changes: [{ kind: 'context', agent: target, file: 'rules', diff, after }],
    });
  };
  const applied = raiseRules(921, agent, 'Current workspace rules');
  await client.call('proposal.decide', { proposal: applied.id, decision: 'approve', subject: applied.subject });

  const existing = raiseRules(922, agent, 'Proposed rules for the existing agent');
  const absent = raiseRules(923, `${agent.split('.')[0]}.absent`, 'Proposed rules for the absent agent');
  const check = async (state: string) => {
    const proposals = await list();
    const absentCard = proposals.find((p) => p.id === absent.id)!;
    const existingCard = proposals.find((p) => p.id === existing.id)!;
    assert.equal(existingCard.changes![0].before, 'Current workspace rules');
    assert.equal(absentCard.state, state);
    assert.equal(absentCard.changes![0].before, undefined);
    assert.equal(absentCard.changes![0].after, 'Proposed rules for the absent agent');
  };
  await check('open');
  await client.call('proposal.decide', { proposal: existing.id, decision: 'reject' });
  await client.call('proposal.decide', { proposal: absent.id, decision: 'reject' });
  await check('rejected');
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

test('only the recipient can review a preferences proposal, including on stream replay', async (t) => {
  const { client: other, daemon, net } = setup();
  const person = daemon.people.add({ display_name: 'Review Owner', role: 'owner' });
  const recipient = second(daemon, net, { person });
  const agent = second(daemon, net, { role: 'agent', name: AGENTS[1].name });
  const restricted = second(daemon, net, { role: 'member', person });
  const callers = [recipient, other, agent];
  t.after(() => {
    callers.forEach((client) => client.close());
    restricted.close();
  });
  const seen: Event[] = [];
  const outside: Event[] = [];
  recipient.onEvent((event) => seen.push(event));
  other.onEvent((event) => outside.push(event));
  agent.onEvent((event) => outside.push(event));
  await Promise.all(callers.map((client) => client.start()));
  const topics = ['proposals', 'for_you'] as const;
  await Promise.all(callers.map((client) => client.subscribe([...topics])));
  const since = daemon.log.head;
  const review = daemon.script.proposals.raise({
    id: 932,
    agent: person,
    kind: 'preferences',
    title: 'Consolidate your preferences',
    diff: 'Replace two rules about labels with one.',
  });

  await until(() => seen.some((event) => event.type === 'for_you.opened'), 'preference review notice');
  assert.ok(seen.some((event) => event.type === 'proposal.raised' && event.agent === person));
  const opened = seen.find((event) => event.type === 'for_you.opened')!.data as ForYouOpened;
  assert.equal(opened.item.id, String(review.id));
  assert.deepEqual(opened.notice, {
    id: `proposal:${review.id}`,
    kind: 'review',
    title: 'Review your preferences',
    body: '',
    silent: false,
  });

  const card = (await recipient.call('proposal.list', {})).proposals.find((proposal) => proposal.id === review.id)!;
  assert.equal(card.diff, review.diff);
  assert.deepEqual(card.changes, [{ kind: 'preferences', agent: person, diff: review.diff }]);
  const raised = seen.find((event) => event.type === 'proposal.raised');
  assert.equal(Object.hasOwn(raised!.data.proposal as object, 'changes'), false);
  const findReview = async (caller: typeof recipient, state: string) =>
    (await caller.call('proposal.list', { state })).proposals.find((proposal) => proposal.id === review.id);
  assert.equal((await findReview(recipient, 'open'))?.state, 'open');
  assert.equal(await findReview(recipient, 'approved'), undefined);
  assert.equal(await findReview(other, 'open'), undefined);
  assert.ok((await recipient.call('requests.view', {})).turn.some((row) => row.proposal?.id === review.id));
  for (const caller of [other, agent]) {
    assert.ok(!(await caller.call('proposal.list', {})).proposals.some((proposal) => proposal.id === review.id));
  }
  assert.ok(!(await other.call('requests.view', {})).turn.some((row) => row.proposal?.id === review.id));
  assert.equal(outside.length, 0);

  const approval = { proposal: review.id, decision: 'approve' as const, subject: card.subject, request_id: 'preferences-approval' };
  await restricted.start();
  await assert.rejects(restricted.call('proposal.withdraw', { proposal: card.id }), { gate: 'role' });
  await assert.rejects(other.call('proposal.decide', approval), { code: 'not_found' });
  await assert.rejects(recipient.call('proposal.decide', { proposal: card.id, decision: 'approve' }), { code: 'bad_request' });

  const reason = 'These preferences changed while the review was open.';
  daemon.proposals.failApply.set(card.id, reason);
  await assert.rejects(recipient.call('proposal.decide', approval), { message: reason });
  await until(() => seen.some((event) => event.type === 'for_you.changed'), 'refused preference review patch');
  assert.ok(JSON.stringify(seen.find((event) => event.type === 'for_you.changed')?.data).includes(reason));
  assert.equal(outside.length, 0);
  daemon.proposals.failApply.delete(card.id);
  await recipient.call('proposal.decide', approval);
  assert.equal((await findReview(recipient, 'approved'))?.state, 'approved');
  assert.equal(await findReview(recipient, 'open'), undefined);
  assert.equal(await findReview(other, 'approved'), undefined);
  await assert.rejects(other.call('proposal.decide', approval), { code: 'not_found' });
  assert.ok((await recipient.call('requests.view', {})).decided.some((row) => row.proposal?.id === review.id));
  assert.ok(!(await other.call('requests.view', {})).decided.some((row) => row.proposal?.id === review.id));
  await until(() => seen.some((event) => event.type === 'for_you.closed'), 'preference review closed');
  assert.ok(seen.some((event) => event.type === 'proposal.settled' && event.agent === person));
  assert.equal(outside.length, 0);

  seen.length = 0;
  const replay = [second(daemon, net, { person }), second(daemon, net)];
  t.after(() => replay.forEach((client) => client.close()));
  replay[0].onEvent((event) => seen.push(event));
  replay[1].onEvent((event) => outside.push(event));
  await Promise.all(replay.map((client) => client.start()));
  await Promise.all(replay.map((client) => client.call('subscribe', { topics: [...topics], since })));
  await until(() => seen.length === 6, 'replayed preference review events');
  assert.equal(outside.length, 0);
});

test('a pull request proposal is answered merge, send back with pictures, fix or skip, and skip leaves it for the agent to go on', async (t) => {
  const { client, daemon } = setup();
  t.after(() => client.close());
  applySeeds(daemon, 'proposal-pull-requests');
  await client.start();
  const { proposals } = await client.call('proposal.list', {});
  const byState = (state: string) => proposals.find((p) => p.pull_request?.state === state)!;
  const [ready, failed, changes] = ['merge_ready', 'checks_failed', 'changes_requested'].map(byState);
  assert.equal(failed.pull_request?.failure?.tries, 3);
  assert.equal(changes.pull_request?.review?.comments.length, 3);
  await client.call('proposal.decide', { proposal: ready.id, decision: 'reject', note: 'Badge is clipped', images: ['0123456789abcdef'] });
  await assert.rejects(
    client.call('proposal.decide', { proposal: failed.id, decision: 'reject', images: ['not-an-id'] }),
    (e: RpcError) => e.code === 'bad_request',
  );
  await client.call('proposal.decide', { proposal: failed.id, decision: 'skip' });
  await client.call('proposal.decide', { proposal: changes.id, decision: 'approve', subject: changes.subject });
  const now = (await client.call('proposal.list', {})).proposals;
  assert.deepEqual(now.find((p) => p.id === ready.id)?.images, ['0123456789abcdef']);
  assert.equal(now.find((p) => p.id === failed.id)?.state, 'skipped');
  assert.equal(now.find((p) => p.id === changes.id)?.state, 'approved');
});

test('skip is for a pull request alone', async (t) => {
  const { client, daemon } = setup();
  t.after(() => client.close());
  applySeeds(daemon, 'proposals');
  await client.start();
  const { proposals } = await client.call('proposal.list', {});
  await assert.rejects(
    client.call('proposal.decide', { proposal: proposals[0].id, decision: 'skip' }),
    (e: RpcError) => e.code === 'bad_request',
  );
});

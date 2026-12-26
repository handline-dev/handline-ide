import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { AGENTS } from '#src/fixtures.ts';
import { second, setup } from '#src/helpers.ts';

const AGENT = AGENTS[0].name;
const ASKER = AGENTS[1].name;

test("an agent's agent.move is kept as a proposal, and only the owner's approve moves the agent", async () => {
  const s = setup();
  await s.client.start();
  const asker = second(s.daemon, s.net, { role: 'agent', client: ASKER, name: ASKER });
  await asker.start();
  try {
    const session = s.daemon.sessions.get(AGENT)!;
    session.state = 'idle';
    const before = session.fx.account;
    const asked = await asker.call('agent.move', { agent: AGENT, account: 'beta', request_id: 'm1' });
    assert.equal(asked.accepted, false);
    assert.equal(session.fx.account, before);
    const again = await asker.call('agent.move', { agent: AGENT, account: 'beta', request_id: 'm2' });
    assert.equal(again.proposal, asked.proposal);
    await assert.rejects(
      asker.call('agent.move', { agent: AGENT, account: '', request_id: 'm3' }),
      (e: RpcError) => e.code === 'bad_request',
    );

    const { proposals } = await s.client.call('proposal.list', {});
    const card = proposals.find((p) => p.id === asked.proposal)!;
    assert.equal(card.kind, 'call');
    assert.equal(card.state, 'open');
    await s.client.call('proposal.decide', { proposal: card.id, decision: 'approve', subject: card.subject });
    assert.equal(session.fx.account, 'beta');
  } finally {
    asker.close();
    s.client.close();
  }
});

test("the owner's reject of an agent's move leaves the agent where it is", async () => {
  const s = setup();
  await s.client.start();
  const asker = second(s.daemon, s.net, { role: 'agent', client: ASKER, name: ASKER });
  await asker.start();
  try {
    const session = s.daemon.sessions.get(AGENT)!;
    const before = session.fx.account;
    const asked = await asker.call('agent.move', { agent: AGENT, account: 'beta', request_id: 'm1' });
    await s.client.call('proposal.decide', { proposal: asked.proposal as number, decision: 'reject' });
    assert.equal(session.fx.account, before);
  } finally {
    asker.close();
    s.client.close();
  }
});

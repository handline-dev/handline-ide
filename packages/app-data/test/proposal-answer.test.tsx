import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import { useProposalAnswer } from '#src/index.ts';
import { mount, openStore, probe, refuse, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

async function screen(decide: () => unknown = () => ({})) {
  const stub = stubClient((m) => {
    if (m === 'proposal.list') return { proposals: [{ id: 4, kind: 'add', subject: 's1', state: 'proposed' }] };
    return m === 'proposal.decide' ? decide() : {};
  });
  const v = probe(() => useProposalAnswer(4));
  await mount(openStore(stub), v.node);
  await until(() => v.get().listed, 'the proposal');
  return { stub, v };
}

it('an Allow names the subject that was shown; a Deny names none', async () => {
  const { stub, v } = await screen();
  expect(await act(() => v.get().answer('approve', { ui: 'save' }))).toEqual({ end: 'taken' });
  await act(() => v.get().answer('reject', { ui: 'save' }));
  const [allow, deny] = stub.calls.filter((c) => c.method === 'proposal.decide').map((c) => c.params);
  expect(allow).toMatchObject({ proposal: 4, decision: 'approve', subject: 's1', worktrees: { ui: 'save' } });
  expect(deny).not.toHaveProperty('subject');
  expect(deny).not.toHaveProperty('worktrees');
});

it('one changed since it was shown stays off; another no is said in its words', async () => {
  const changed = await screen(() => {
    throw refuse('changed', 'proposal_changed');
  });
  expect(await act(() => changed.v.get().answer('approve'))).toEqual({ end: 'changed' });
  expect(changed.v.get().changed).toBe(true);
  await unmount();
  const refused = await screen(() => {
    throw refuse('no room', 'limit');
  });
  expect(await act(() => refused.v.get().answer('approve'))).toMatchObject({ end: 'refused', onStep: false });
  expect(refused.v.get().changed).toBe(false);
});

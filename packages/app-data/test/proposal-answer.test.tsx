import { RpcError } from '@handline/client';
import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import { useAnyUnread, useProposalAnswer, useProposalNote, useProposalText } from '#src/index.ts';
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
  expect(await act(() => v.get().answer('approve', { worktrees: { ui: 'save' } }))).toEqual({ end: 'taken' });
  await act(() => v.get().answer('reject', { worktrees: { ui: 'save' } }));
  const [allow, deny] = stub.calls.filter((c) => c.method === 'proposal.decide').map((c) => c.params);
  expect(allow).toMatchObject({ proposal: 4, decision: 'approve', subject: 's1', worktrees: { ui: 'save' } });
  expect(deny).not.toHaveProperty('subject');
  expect(deny).not.toHaveProperty('worktrees');
  expect(deny).not.toHaveProperty('note');
});

it('words go with either answer; a refused one gives them back, for that answer alone', async () => {
  let full = true;
  const { stub, v } = await screen(() => {
    if (full) throw refuse('no room', 'limit');
    return {};
  });
  await act(() => v.get().answer('approve', { note: 'once only' }));
  expect(v.get().keptNote('approve')).toBe('once only');
  expect(v.get().keptNote('reject')).toBeUndefined();
  await act(() => v.get().answer('approve'));
  expect(v.get().keptNote('approve')).toBe('once only'); // a short press has no box to empty
  await act(() => v.get().answer('approve', { note: '' }));
  expect(v.get().keptNote('approve')).toBe('');
  full = false;
  await act(() => v.get().answer('approve', { note: 'once only' }));
  expect(v.get().keptNote('approve')).toBeUndefined();
  await act(() => v.get().answer('reject', { note: 'after the release' }));
  expect(stub.calls.filter((c) => c.method === 'proposal.decide').map((c) => (c.params as { note?: string }).note)).toEqual([
    'once only',
    undefined,
    undefined,
    'once only',
    'after the release',
  ]);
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

it('a hang whose place was taken is told apart from a changed one, and can be allowed again', async () => {
  const [old, now] = [
    { stand: 'easel', at: [1, 1] },
    { stand: 'easel', at: [2, 2] },
  ] as const;
  const hang = (place: object) => ({ id: 4, kind: 'hang', subject: 's1', state: 'open', hang: { kind: 'link', ref: 'x', place } });
  let taken = true;
  const stub = stubClient((m) => {
    if (m === 'proposal.list') return { proposals: [hang(taken ? old : now)] };
    if (m !== 'proposal.decide' || !taken) return {};
    taken = false;
    throw new RpcError('refused', 'moved', { reason: 'moved', gate: 'proposal_changed', proposal: hang(now) });
  });
  const v = probe(() => useProposalAnswer(4));
  await mount(openStore(stub), v.node);
  await until(() => v.get().listed, 'the proposal');
  expect(await act(() => v.get().answer('approve', { place: { ...old, at: [...old.at] } }))).toEqual({ end: 'moved' });
  await until(() => v.get().listed?.hang?.place?.at?.[0] === 2, 'the new place');
  expect(v.get()).toMatchObject({ changed: false, listed: { hang: { place: now } } });
  expect(await act(() => v.get().answer('approve', { place: v.get().listed?.hang?.place }))).toEqual({ end: 'taken' });
  const sent = stub.calls.filter((c) => c.method === 'proposal.decide').map((c) => c.params);
  expect(sent).toMatchObject([{ hang_place: old }, { hang_place: now }]);
});

it('a prompt change is not to be allowed until its new text is read, and a read that brings none says so', async () => {
  const row: { changes?: object[] } = {};
  const stub = stubClient((m) =>
    m === 'proposal.list' ? { proposals: [{ id: 4, kind: 'context', subject: 's1', state: 'open', ...row }] } : {},
  );
  const v = probe(() => {
    const a = useProposalAnswer(4);
    return { ...a, ...useProposalText(a.listed), any: useAnyUnread([4]) };
  });
  await mount(openStore(stub), v.node);
  await until(() => v.get().text === 'failed', 'the read to end');
  expect(v.get()).toMatchObject({ unread: true, any: true });
  row.changes = [{ kind: 'context', agent: 'a1', file: 'role', diff: '', after: 'New' }];
  await act(async () => v.get().retry());
  await until(() => v.get().text === 'read', 'the text');
  expect(v.get()).toMatchObject({ unread: false, any: false });
});

it('a preferences review takes neither answer until its listed changes are available', async () => {
  const summary = { id: 4, kind: 'preferences', subject: 's1', state: 'open', diff: 'Replace two preferences.' };
  let proposals: object[] = [];
  const stub = stubClient((method) => (method === 'proposal.list' ? { proposals } : {}));
  const v = probe(() => {
    const answer = useProposalAnswer(4, 'preferences');
    return { ...answer, ...useProposalText(answer.listed) };
  });
  await mount(openStore(stub), v.node);
  await until(() => stub.count('proposal.list') > 0, 'the first read');
  const answerBoth = async () => {
    await act(() => v.get().answer('approve'));
    await act(() => v.get().answer('reject', { note: 'Keep these' }));
  };
  expect(v.get().reviewUnread).toBe(true);
  await answerBoth();

  proposals = [summary];
  await act(async () => v.get().retry());
  await until(() => v.get().text === 'failed', 'the summary without changes');
  expect(v.get()).toMatchObject({ unread: true, reviewUnread: true });
  await answerBoth();
  expect(stub.count('proposal.decide')).toBe(0);

  proposals = [
    { ...summary, changes: [{ kind: 'preferences', agent: 'p2', diff: 'Replace “Use short labels” with “Keep labels brief”.' }] },
  ];
  await act(async () => v.get().retry());
  await until(() => v.get().text === 'read', 'the complete review');
  expect(v.get()).toMatchObject({ unread: false, reviewUnread: false });
  await answerBoth();
  expect(stub.count('proposal.decide')).toBe(2);
});

it('the words that went with an answer show from the press, then as the daemon kept them', async () => {
  let take = (_: object) => {};
  const kept = { id: 4, kind: 'add', subject: 's1', state: 'open' };
  const stub = stubClient((m) => {
    if (m === 'proposal.list') return { proposals: [{ ...kept }] };
    return m === 'proposal.decide' ? new Promise((r) => (take = r)) : {};
  });
  const v = probe(() => {
    const a = useProposalAnswer(4);
    return { ...a, note: useProposalNote(a.listed) };
  });
  await mount(openStore(stub), v.node);
  await until(() => v.get().listed, 'the proposal');
  expect(v.get().note).toBeUndefined();
  let said: Promise<unknown> = Promise.resolve();
  await act(async () => void (said = v.get().answer('reject', { note: 'Not now\nAsk again' })));
  await until(() => v.get().note, 'the note at the press');
  expect(v.get().note).toBe('Not now\nAsk again');
  Object.assign(kept, { state: 'rejected', note: 'Not now Ask again' });
  await act(async () => {
    take({});
    await said;
  });
  await until(() => v.get().note === 'Not now Ask again', 'the note as kept');
});

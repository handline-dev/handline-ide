import { QueryClient, QueryObserver } from '@tanstack/react-query';
import { expect, it } from 'vitest';
import type { Event as WireEvent } from '@handline/client';
import { EVENT_REQUIRED } from '#src/generated/reads.ts';
import { applyEvent, qk, resync } from '#src/index.ts';

const D = 'd1';
const ev = (type: string): WireEvent =>
  ({ cursor: 1, topic: 'devices', type, at: 't', actor: null, agent: null, title: null, target: null, data: {} }) as WireEvent;

/** An open devices list whose every read waits until the test answers it. */
function openList() {
  const qc = new QueryClient();
  const answers: (() => void)[] = [];
  const obs = new QueryObserver(qc, {
    queryKey: qk.resource(D, 'devices.list'),
    queryFn: () => new Promise<number>((r) => answers.push(() => r(0))),
  });
  const off = obs.subscribe(() => {});
  const settle = () => new Promise((r) => setTimeout(r, 0));
  return { qc, answers, off, settle };
}

it('events while a read is out send one more read after it, not one each', async () => {
  const { qc, answers, off, settle } = openList();
  answers[0]!();
  await settle();
  expect(answers).toHaveLength(1);

  for (let i = 0; i < 5; i++) applyEvent({ qc, d: D, me: 'me', author: 'me', now: 't' }, ev('device.paired'));
  await settle();
  expect(answers).toHaveLength(2);
  for (let i = 0; i < 5; i++) applyEvent({ qc, d: D, me: 'me', author: 'me', now: 't' }, ev('device.revoked'));
  resync(qc, D);
  await settle();
  expect(answers).toHaveLength(2);

  answers[1]!();
  await settle();
  expect(answers).toHaveLength(3);
  answers[2]!();
  await settle();
  expect(answers).toHaveLength(3);
  off();
});

it('a list nobody has open is only marked stale', async () => {
  const { qc, answers, off, settle } = openList();
  answers[0]!();
  await settle();
  off();
  applyEvent({ qc, d: D, me: 'me', author: 'me', now: 't' }, ev('device.paired'));
  await settle();
  expect(answers).toHaveLength(1);
  expect(qc.getQueryCache().find({ queryKey: qk.resource(D, 'devices.list') })?.state.isInvalidated).toBe(true);
});

it('a write that cancels the read for its guess is not undone by a read sent before it', async () => {
  const { qc, answers, off, settle } = openList();
  answers[0]!();
  await settle();
  applyEvent({ qc, d: D, me: 'me', author: 'me', now: 't' }, ev('device.paired'));
  applyEvent({ qc, d: D, me: 'me', author: 'me', now: 't' }, ev('device.paired'));
  await qc.cancelQueries({ queryKey: qk.resource(D, 'devices.list') });
  await settle();
  expect(answers).toHaveLength(2);
  expect(qc.getQueryCache().find({ queryKey: qk.resource(D, 'devices.list') })?.state.isInvalidated).toBe(true);
  off();
});

it('an older answer landing after an event keeps what the event wrote until the next read', async () => {
  const qc = new QueryClient();
  const c = { qc, d: D, me: 'me', author: 'me', now: 't' };
  const answers: (() => void)[] = [];
  const obs = new QueryObserver(qc, {
    queryKey: qk.agent(D, 'a'),
    queryFn: () => new Promise<object>((r) => answers.push(() => r({ key: 'a', state: 'idle', terminal: 'old' }))),
  });
  const off = obs.subscribe(() => {});
  const settle = () => new Promise((r) => setTimeout(r, 0));
  answers[0]!();
  await settle();
  applyEvent(c, { ...ev('agent.control'), agent: 'a' });
  await settle();
  expect(answers).toHaveLength(2);
  const data = { ...Object.fromEntries((EVENT_REQUIRED['agent.changed'] ?? []).map((f) => [f, null])), key: 'a', state: 'working' };
  applyEvent(c, { ...ev('agent.changed'), topic: 'agents', data } as WireEvent);
  answers[1]!();
  await settle();
  expect(qc.getQueryData(qk.agent(D, 'a'))).toMatchObject({ state: 'working', terminal: 'old' });
  expect(answers).toHaveLength(3);
  off();
});

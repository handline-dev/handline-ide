import { QueryClient } from '@tanstack/react-query';
import { beforeEach, expect, it } from 'vitest';
import type { Event as WireEvent } from '@handline/client';
import { applyEvent, keyOf, qk } from '#src/index.ts';
import { holdReads } from '#src/reread.ts';

const D = 'd1';
let qc: QueryClient;
beforeEach(() => {
  qc = new QueryClient();
});

const row = (task: number | null, title: string, id = '') => ({ task, title, source: task == null ? 'machine' : 'task', id });
const counts = (turn: number) => ({ turn, by: {}, new: 0, workspaces: {} });
const view = (over: object = {}) => ({
  turn: [row(1, 'one'), row(2, 'two')],
  alerts: [],
  later: [],
  decided: [{ at: 'x' }],
  decided_more: false,
  counts: counts(2),
  cursor: 1,
  ...over,
});
const change = (over: object = {}) => ({
  view: {
    order: { turn: ['t2', 't3'], alerts: ['machine:disk'], later: [] },
    rows: { turn: { t3: row(3, 'three') }, alerts: { 'machine:disk': row(null, 'disk full', 'disk') }, later: {} },
    counts: counts(2),
    ...over,
  },
  pending: { order: { answer: ['t3'], comments: [] }, rows: { answer: { t3: row(3, 'three') }, comments: {} } },
});
const event = (requests: object, cursor = 5): WireEvent => ({
  cursor,
  topic: 'for_you',
  type: 'for_you.changed',
  at: 't',
  actor: null,
  agent: 'founder',
  title: null,
  target: null,
  data: { requests },
});
const apply = (requests: object, cursor?: number) => applyEvent({ qc, d: D, me: 'me', author: 'me', now: 't' }, event(requests, cursor));
const viewKey = (limit = 10) => keyOf(D, 'requests.view', { decided_limit: limit });
const stale = (key: readonly unknown[]) => qc.getQueryState(key)?.isInvalidated === true;
const titles = (rows: { title: string }[]) => rows.map((r) => r.title);

it('a change builds each section from its order, a row from the change or else the cached one, and takes the counts', () => {
  qc.setQueryData(viewKey(), view());
  qc.setQueryData(qk.resource(D, 'requests.pending'), { answer: [row(2, 'two')], comments: [row(9, 'nine')], cursor: 1 });
  apply(change());
  const v = qc.getQueryData<ReturnType<typeof view>>(viewKey())!;
  expect(titles(v.turn)).toEqual(['two', 'three']);
  expect(titles(v.alerts)).toEqual(['disk full']);
  expect(v.counts).toEqual(counts(2));
  expect(v.decided).toEqual([{ at: 'x' }]);
  const p = qc.getQueryData<{ answer: { title: string }[]; comments: { title: string }[] }>(qk.resource(D, 'requests.pending'))!;
  expect(titles(p.answer)).toEqual(['three']);
  expect(p.comments).toEqual([]);
  expect(stale(viewKey())).toBe(false);
  expect(stale(qk.resource(D, 'requests.pending'))).toBe(false);
});

it('a row kept that the cached answer does not hold reads that answer again', async () => {
  qc.setQueryData(viewKey(), view({ turn: [row(1, 'one')] }));
  apply(change());
  await Promise.resolve();
  expect(stale(viewKey())).toBe(true);
});

it('a changed decided page replaces the page; a view of a longer page is read again', () => {
  qc.setQueryData(viewKey(), view());
  qc.setQueryData(viewKey(20), view());
  apply(change({ decided: [{ at: 'y' }], decided_more: true }));
  expect(qc.getQueryData(viewKey())).toMatchObject({ decided: [{ at: 'y' }], decided_more: true });
  expect(stale(viewKey(20))).toBe(true);
});

it('an answer a write holds is not patched, and is read when the write lets go', () => {
  qc.setQueryData(viewKey(), view());
  const release = holdReads(qc, [viewKey()]);
  apply(change());
  expect(titles(qc.getQueryData<ReturnType<typeof view>>(viewKey())!.turn)).toEqual(['one', 'two']);
  release();
  expect(stale(viewKey())).toBe(true);
});

it('an answer read at or after the event keeps what it read', () => {
  qc.setQueryData(viewKey(), view({ cursor: 5 }));
  apply(change(), 5);
  expect(titles(qc.getQueryData<ReturnType<typeof view>>(viewKey())!.turn)).toEqual(['one', 'two']);
});

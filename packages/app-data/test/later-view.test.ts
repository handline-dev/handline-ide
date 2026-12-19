import { expect, it } from 'vitest';
import type { RequestsViewRow } from '@handline/client';
import { viewAfterLater } from '#src/later-view.ts';

const THU = new Date(2026, 11, 17, 16, 55).getTime();
const iso = (...d: [number, number, number, number]) => new Date(...d).toISOString();

const row = (id: string, ws: string | null, later?: { until: string }) =>
  ({ source: 'task', id, need: 'decision', workspace: ws, ...(later && { later }) }) as unknown as RequestsViewRow;
const counts = (turn: number, decision: number, workspaces: Record<string, number>) => ({
  turn,
  new: 0,
  by: { approval: 0, decision, question: 0, permission: 0, proposal: 0 },
  workspaces,
});

it('Later moves a row out of turn at once, with its counts; a past time brings it back', () => {
  const a = row('1', 'w');
  const b = row('2', 'w');
  const view = { turn: [a, b], later: [], counts: counts(2, 2, { w: 2 }) };
  const until = iso(2026, 11, 20, 9);
  const off = viewAfterLater(view, { 'task:1': { until } }, THU);
  expect(off.turn).toEqual([b]);
  expect(off.later).toEqual([{ ...a, later: { until } }]);
  expect(off.counts).toEqual(counts(1, 1, { w: 1 }));
  const back = viewAfterLater(off, { 'task:1': { until: new Date(0).toISOString() } }, THU);
  expect(back.turn).toEqual([a, b]);
  expect(back.later).toEqual([]);
  expect(back.counts).toEqual(view.counts);
  expect(viewAfterLater(view, { 'task:9': { until } }, THU)).toEqual(view);
});

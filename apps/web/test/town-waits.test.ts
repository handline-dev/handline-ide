import { describe, expect, it } from 'vitest';
import { waitsOf } from '#src/town/waits.ts';

const names = {
  titleOf: (r: { title: string }) => r.title,
  leadOf: (r: { task: number | null }) => (r.task === null ? '' : `T${r.task}`),
};

const row = (kind: 'decide' | 'ask' | 'allow' | 'note', task: number | null, last_at: string) => ({
  kind,
  task,
  title: `title ${task ?? kind}`,
  last_at,
});
const proposal = (last_at: string) => ({ ...row('allow', null, last_at), source: 'proposal' as const });

describe('waitsOf', () => {
  it('counts every row, sums the kinds and shows the first few in the daemon order', () => {
    const w = waitsOf(
      [[row('decide', 1, 'a'), row('ask', 2, 'c'), row('decide', 3, 'b'), row('allow', null, 'd'), proposal('f'), row('note', 5, 'e')]],
      names,
    );
    expect(w.count).toBe(6);
    expect(w.summary).toBe('2 decisions · 1 question · 1 proposal · 1 permission · 1 note');
    expect(w.top).toEqual([
      { lead: 'T1', title: 'title 1' },
      { lead: 'T2', title: 'title 2' },
      { lead: 'T3', title: 'title 3' },
    ]);
    expect(w.more).toBe(3);
  });

  it('lists several clusters newest first, and nothing for none', () => {
    expect(waitsOf([[row('ask', 1, '2026-01-01')], [row('ask', 2, '2026-02-01')]], names).top.map((t) => t.lead)).toEqual(['T2', 'T1']);
    expect(waitsOf([[]], names)).toEqual({ count: 0, summary: '', top: [], more: 0 });
  });
});

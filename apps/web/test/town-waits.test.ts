import { describe, expect, it } from 'vitest';
import { waitsOf } from '#src/town/waits.ts';
import { noNeeds } from '@handline/app-core/shared';

const names = {
  titleOf: (r: { title: string }) => r.title,
  leadOf: (r: { task: number | null }) => (r.task === null ? '' : `T${r.task}`),
};

const row = (task: number | null, last_at: string) => ({ task, title: `title ${task ?? 'none'}`, last_at });

describe('waitsOf', () => {
  it('says the daemon count and its needs in order, and shows the first few in the daemon order', () => {
    const by = { ...noNeeds(), approval: 1, decision: 2, question: 1, proposal: 1 };
    const w = waitsOf([[row(1, 'a'), row(2, 'c'), row(3, 'b'), row(null, 'd'), row(null, 'f')]], { count: 5, by }, names);
    expect(w.count).toBe(5);
    expect(w.summary).toBe('1 approval · 2 decisions · 1 question · 1 proposal');
    expect(w.top).toEqual([
      { lead: 'T1', title: 'title 1' },
      { lead: 'T2', title: 'title 2' },
      { lead: 'T3', title: 'title 3' },
    ]);
    expect(w.more).toBe(2);
  });

  it('lists several clusters newest first, and nothing for none', () => {
    const one = { count: 2, by: { ...noNeeds(), question: 2 } };
    expect(waitsOf([[row(1, '2026-01-01')], [row(2, '2026-02-01')]], one, names).top.map((t) => t.lead)).toEqual(['T2', 'T1']);
    expect(waitsOf([[]], { count: 0, by: noNeeds() }, names)).toEqual({ count: 0, summary: '', top: [], more: 0 });
  });
});

import { describe, expect, it } from 'vitest';
import { waitsOf } from '#src/town/waits.ts';

const names = {
  titleOf: (r: { title: string }) => r.title,
  leadOf: (r: { task: number | null }) => (r.task === null ? '' : `T${r.task}`),
};

const row = (task: number | null, last_at: string) => ({ task, title: `title ${task ?? 'none'}`, last_at });

describe('waitsOf', () => {
  it('says the daemon count, and shows the first few in the daemon order', () => {
    const w = waitsOf([[row(1, 'a'), row(2, 'c'), row(3, 'b'), row(null, 'd'), row(null, 'f')]], 5, names);
    expect(w.count).toBe(5);
    expect(w.top).toEqual([
      { lead: 'T1', title: 'title 1' },
      { lead: 'T2', title: 'title 2' },
      { lead: 'T3', title: 'title 3' },
    ]);
    expect(w.more).toBe(2);
  });

  it('lists several clusters newest first, and nothing for none', () => {
    expect(waitsOf([[row(1, '2026-01-01')], [row(2, '2026-02-01')]], 2, names).top.map((t) => t.lead)).toEqual(['T2', 'T1']);
    expect(waitsOf([[]], 0, names)).toEqual({ count: 0, top: [], more: 0 });
  });
});

import { changeRows } from '#src/proposal-words.ts';

// One decision asked of several agents: settings proposals (and add proposals, as one new team) from the same asker, with the same why, setting the same values,
// read as one group so the founder answers them at once. Pure.

type P = {
  id: number;
  kind?: string;
  requested_by?: string | null;
  reason?: string | null;
  diff: string;
  changes?: readonly unknown[] | null;
};

function key(p: P): string | null {
  // Members a lead proposes together: the same asker and the same why make one team.
  if (p.kind === 'add') return JSON.stringify(['add', p.requested_by ?? '', (p.reason ?? '').trim()]);
  if (p.kind !== 'settings' || (p.changes?.length ?? 0) > 1) return null;
  const what = changeRows(p.diff, p.kind)
    .map((r) => ('what' in r ? `${r.what}=${r.to}` : r.text))
    .sort();
  return JSON.stringify([p.requested_by ?? '', (p.reason ?? '').trim(), what]);
}

/** The proposals in their order, each group placed where its first member is; a proposal that groups with none is a group of one. */
export function groupSameChange<T extends P>(ps: readonly T[]): T[][] {
  const out: T[][] = [];
  const at = new Map<string, T[]>();
  for (const p of ps) {
    const k = key(p);
    const g = k === null ? undefined : at.get(k);
    if (g) g.push(p);
    else {
      const fresh = [p];
      out.push(fresh);
      if (k !== null) at.set(k, fresh);
    }
  }
  return out;
}

/** Oldest first by when each was raised: a proposal id is random, so it says nothing of order. */
export function byCreated<T extends { id: number; created: string }>(ps: readonly T[]): T[] {
  return [...ps].sort((a, b) => Date.parse(a.created) - Date.parse(b.created) || a.id - b.id);
}

// Proposals of one kind waiting together fold into one row of Your turn, answered at once. Pure.
import type { PendingRequest, RequestsViewRow } from '@handline/client';

// @sort-keys
export const GROUP_LABEL: Record<string, string> = {
  add: 'Add agents',
  context: 'Change prompts',
  hang: 'Show in Town',
  pull: 'Merge pull requests',
  restart: 'Restart agents',
  retire: 'Retire agents',
  rules: 'Change rules',
  run: 'Run a command',
  sandbox: 'Let agents reach a site',
  schedule: 'Schedule messages',
  settings: 'Change settings',
};

/** The kind a row folds by: a stopped agent's restart or a proposal's kind; none for any other row, for a bundle, whose changes differ, for a run already running, for a
 *  secret ask, which only its own values answer, and for a run on a task, which is that task's row. */
export const kindOf = (p: PendingRequest): string | null => {
  if ((p as RequestsViewRow).pull?.kind === 'merge') return 'pull';
  if (p.source === 'stopped_agent') return 'restart';
  const x = p.source === 'proposal' && p.id ? (p as RequestsViewRow).proposal : undefined;
  const alone = x?.kind === 'bundle' || x?.kind === 'secret' || x?.run?.state === 'running' || p.task !== null;
  return x?.kind && !alone ? x.kind : null;
};

export type Fold<T> = { one: T } | { kind: string; rows: T[] };

/** The rows in order, two or more stopped agents or proposals of one kind folded where the first of them stands. Rows of a joined Mac stay single. */
export function foldTurn<T extends { p: PendingRequest; cluster: string }>(rows: T[]): Fold<T>[] {
  const of = (x: T) => (x.cluster ? null : kindOf(x.p));
  const count = new Map<string, number>();
  for (const x of rows) {
    const k = of(x);
    if (k) count.set(k, (count.get(k) ?? 0) + 1);
  }
  const out: Fold<T>[] = [];
  const at = new Map<string, T[]>();
  for (const x of rows) {
    const k = of(x);
    if (!k || (count.get(k) ?? 0) < 2) out.push({ one: x });
    else if (at.has(k)) at.get(k)!.push(x);
    else {
      const g = [x];
      at.set(k, g);
      out.push({ kind: k, rows: g });
    }
  }
  return out;
}

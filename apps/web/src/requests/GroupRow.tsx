// Proposals of one kind waiting together fold into one row of Your turn, answered at once: Deny all, Allow all (Run all for commands).
import { Unfold } from '#src/ui/Grow.tsx';
import { useAnyUnread, usePending } from '@handline/app-data';
import { turnKey } from '@handline/app-core/requests';
import type { PendingRequest, RequestsViewRow } from '@handline/client';
import { Check, ChevronRight, Lightbulb, Play, X } from 'lucide-react';
import { type ReactNode } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { useRowActions } from '#src/requests/RowMenu.tsx';
import { Button } from '#src/ui/Button.tsx';
import { useKept } from '@handline/app-react';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';

// @sort-keys
const LABEL: Record<string, string> = {
  add: 'Add agents',
  context: 'Change prompts',
  hang: 'Hang in Town',
  retire: 'Retire agents',
  rules: 'Change rules',
  run: 'Run a command',
  sandbox: 'Let agents reach a site',
  schedule: 'Schedule messages',
  settings: 'Change settings',
};

/** The kind a proposal row folds by; none for any other row, for a bundle, whose changes differ, for a run already running, for a
 *  secret ask, which only its own values answer, and for a run on a task, which is that task's row. */
const kindOf = (p: PendingRequest): string | null => {
  const x = p.source === 'proposal' && p.id ? (p as RequestsViewRow).proposal : undefined;
  const alone = x?.kind === 'bundle' || x?.kind === 'secret' || x?.run?.state === 'running' || p.task !== null;
  return x?.kind && !alone ? x.kind : null;
};

export type Fold<T> = { one: T } | { kind: string; rows: T[] };

/** The rows in order, two or more proposals of one kind folded where the first of them stands. Rows of a joined Mac stay single. */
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

const SHUT_AT_FIRST = false;

export function GroupRow({ kind, rows, children }: { kind: string; rows: PendingRequest[]; children: ReactNode }) {
  const [open, setOpen] = useKept(`group-open:${kind}`, SHUT_AT_FIRST);
  const busy = usePending('proposal.decide').find((w) => rows.some((p) => Number(p.id) === w.proposal))?.decision;
  const act = useRowActions();
  const lost = useLost();
  const unread = useAnyUnread(rows.map((p) => Number(p.id)));
  const keep = useKeepPlace(open);
  const run = kind === 'run';
  const answer = (decision: 'approve' | 'reject') => {
    void act.answer(
      rows.map((p) => ({ keys: [turnKey(p)], proposal: Number(p.id), p })),
      decision,
    );
  };
  return (
    <div className="flex flex-col border-b border-border">
      <div className="flex min-h-12 items-center gap-2 px-2 py-2">
        <button
          type="button"
          aria-expanded={open}
          {...keep}
          onClick={() => setOpen(!open)}
          className="flex min-w-0 flex-1 items-center gap-2 rounded-md text-left outline-none focus-visible:ring-2 focus-visible:ring-accent"
        >
          <ChevronRight size={14} className={`shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />
          <Lightbulb size={16} className="shrink-0 text-muted" />
          <span className="truncate font-medium text-fg">{LABEL[kind] ?? kind}</span>
          <span className="shrink-0 rounded-full bg-hover px-1.5 text-xs text-muted tabular-nums">{rows.length}</span>
        </button>
        <Button icon={<X />} busy={busy === 'reject'} disabled={!!busy || lost} onClick={() => answer('reject')}>
          Deny all
        </Button>
        <Button
          icon={run ? <Play /> : <Check />}
          busy={busy === 'approve'}
          disabled={!!busy || lost || unread}
          onClick={() => answer('approve')}
        >
          Allow all
        </Button>
      </div>
      <Unfold open={open} className="pl-6">
        {children}
      </Unfold>
    </div>
  );
}

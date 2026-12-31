// Proposals of one kind waiting together fold into one row of Your turn, answered at once: Deny all, Allow all (Run all for commands).
// Stopped agents fold the same way, under Restart all.
import { Unfold } from '#src/ui/Grow.tsx';
import { tasksWait, useAnyUnread, usePending, useWrite } from '@handline/app-data';
import { GROUP_LABEL, turnKey } from '@handline/app-core/requests';
import type { PendingRequest } from '@handline/client';
import { Check, ChevronRight, Play, X } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import type { RequestsViewRow } from '@handline/client';
import { useLost } from '#src/connection/lost.ts';
import { useRowActions } from '#src/requests/RowMenu.tsx';
import { Button } from '#src/ui/Button.tsx';
import { KindIcon } from '#src/requests/KindIcon.tsx';
import { useKept } from '@handline/app-react';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { RestartAll, stoppedWaits } from '#src/requests/StoppedLine.tsx';

const SHUT_AT_FIRST = false;

export function GroupRow({ kind, rows, children }: { kind: string; rows: PendingRequest[]; children: ReactNode }) {
  const [open, setOpen] = useKept(`group-open:${kind}`, SHUT_AT_FIRST);
  const busy = usePending('proposal.decide').find((w) => rows.some((p) => Number(p.id) === w.proposal))?.decision;
  const act = useRowActions();
  const lost = useLost();
  const unread = useAnyUnread(rows.map((p) => Number(p.id)));
  const keep = useKeepPlace(open);
  const run = kind === 'run';
  const pull = kind === 'pull';
  const restart = kind === 'restart';
  const approve = useWrite('task.ok');
  const [merging, setMerging] = useState(false);
  const mergeAll = async () => {
    setMerging(true);
    try {
      await Promise.allSettled(
        rows.flatMap((p) =>
          (p as RequestsViewRow).pull && p.task !== null
            ? [approve.mutateAsync({ task: p.task, ready: (p as RequestsViewRow).pull!.ready })]
            : [],
        ),
      );
    } finally {
      setMerging(false);
    }
  };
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
          data-enter-row
          aria-expanded={open}
          {...keep}
          onClick={() => setOpen(!open)}
          className="flex min-w-0 flex-1 items-center gap-2 rounded-md text-left outline-none focus-visible:ring-2 focus-visible:ring-accent"
        >
          <ChevronRight size={14} className={`shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />
          {restart ? (
            <span className="grid size-4 shrink-0 place-items-center">
              <ActivityIcon act="error" />
            </span>
          ) : (
            <KindIcon kind={kind} className="shrink-0" />
          )}
          <span className="truncate font-medium text-fg">{GROUP_LABEL[kind] ?? kind}</span>
          <span className="shrink-0 rounded-full bg-hover px-1.5 text-xs text-muted tabular-nums">{rows.length}</span>
          {restart && <span className="truncate text-muted">{tasksWait(stoppedWaits(rows))}</span>}
        </button>
        {restart ? (
          <RestartAll rows={rows} />
        ) : pull ? (
          <Button variant="primary" icon={<Check />} busy={merging} disabled={merging || lost} onClick={() => void mergeAll()}>
            Merge all
          </Button>
        ) : (
          <>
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
          </>
        )}
      </div>
      <Unfold open={open} className="pl-6">
        {children}
      </Unfold>
    </div>
  );
}

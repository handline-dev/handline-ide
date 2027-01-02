// The person's requests with work still given to agents: the In progress section above Your turn.
import { useState, type MouseEvent } from 'react';
import type { InProgressRequest } from '@handline/client';
import { agoOrDate } from '@handline/app-core/shared';
import { progressLine, progressMark, useNameOf, useRead } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import { LoaderCircle } from 'lucide-react';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { STATE } from '#src/ui/taskLook.tsx';
import { RowBox, useApart } from '#src/requests/SelectBox.tsx';
import { Section } from '#src/requests/Sections.tsx';

/** The In progress section, its rows in the order given, folded each time the list opens. It is drawn once the read it comes from has. */
export function InProgress({
  items,
  painted,
  onPick,
}: {
  items: InProgressRequest[];
  painted: (id: number) => boolean;
  onPick: (id: number) => void;
}) {
  const [open, setOpen] = useState(false);
  return (
    <Section
      title="In progress"
      pin="progress"
      icon={<LoaderCircle size={14} aria-hidden className="spin-slow shrink-0 text-accent" />}
      rows={items.map((r) => ({ key: `progress:${r.task}`, scope: 'progress' as const, task: r.task }))}
      empty=""
      fold={{ open, setOpen }}
    >
      {items.map((r) => (
        <Line key={r.task} r={r} painted={painted(r.task)} onPick={() => onPick(r.task)} />
      ))}
    </Section>
  );
}

/** One request: its mark, title, workspace and time, and under them where its work stands. */
function Line({ r, painted, onPick }: { r: InProgressRequest; painted: boolean; onPick: () => void }) {
  const now = useNow(60_000);
  const workspaces = useRead('workspaces.list', {}).data?.workspaces;
  const workspace = workspaces?.find((w) => w.key === r.workspace)?.name ?? r.workspace;
  // Every listed row has a mark: one that waits on the person is not listed.
  const s = STATE[progressMark(r) ?? 'queued'];
  const nameOf = useNameOf();
  const { text, stop } = progressLine(r, nameOf);
  const row = { key: `progress:${r.task}`, scope: 'progress' as const, task: r.task };
  const apart = useApart(row);
  const open = useOpenable(taskOf(r.task));
  return (
    <div
      data-pick-key={row.key}
      className={`flex min-w-0 items-start gap-2.5 px-2 py-2 text-sm hover:bg-hover/30 ${painted ? 'bg-selected' : ''} ${apart ? 'opacity-40' : ''}`}
    >
      <RowBox row={row} label={r.title} className="mt-1.5" />
      <button
        type="button"
        data-enter-row
        {...open}
        onClick={(e: MouseEvent) => (!e.metaKey && !e.ctrlKey && !e.altKey ? onPick() : open.onClick(e))}
        className="flex min-w-0 flex-1 gap-2.5 text-left"
      >
        <span role="img" aria-label={s.word} className={`mt-0.5 grid size-5 shrink-0 place-items-center rounded-md ${s.tone}`}>
          <s.icon size={12} strokeWidth={3} />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate">
            <span className="font-medium text-fg">{r.title}</span>
            {workspace && <span className="ml-2 text-xs text-muted">{workspace}</span>}
          </span>
          <span className="block h-4 truncate text-xs leading-4 text-muted">
            {text}
            {stop && (
              <>
                {text && ' · '}
                <span className={stop.red ? 'text-danger' : ''}>{stop.text}</span>
              </>
            )}
          </span>
        </span>
        <span className="shrink-0 text-xs text-muted tabular-nums">{r.since && agoOrDate(r.since, now)}</span>
      </button>
    </div>
  );
}

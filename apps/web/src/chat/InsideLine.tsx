// A restart or a task update taken into a run of steps: one plain row of its list.
import type { TaskCard, TaskEvent } from '@handline/app-core/chat';
import type { TimelineEntry, TurnRecord } from '@handline/app-core/shared';
import type { ReactNode } from 'react';
import type { TranscriptItem } from '@handline/client';
import { ListChecks, RotateCw } from 'lucide-react';
import { compactionLabel } from '@handline/app-core/chat';
import { taskOfId } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { usePreview } from '#src/ui/refs.tsx';

export function RestartRow({ s }: { s: NonNullable<TranscriptItem['session']> }) {
  return (
    <div className="flex min-w-0 items-center gap-2 py-0.5 text-muted">
      <RotateCw size={12} className="shrink-0" />
      <span className="truncate">
        {compactionLabel({
          ...(s.cause ? { cause: s.cause } : {}),
          ...(s.resumed ? { resumed: true } : {}),
          ...(s.changed ? { changed: s.changed } : {}),
        })}
      </span>
    </div>
  );
}

export function TaskRow({ e }: { e: TaskEvent }) {
  const open = useOpenable(taskOfId(e.id));
  const preview = usePreview();
  return (
    <button type="button" {...open} className="flex min-w-0 items-center gap-2 py-0.5 text-left text-muted hover:text-fg">
      <ListChecks size={12} className="shrink-0" />
      <span className="shrink-0">{e.id}</span>
      <span className="min-w-0 truncate text-fg">{preview(e.detail || e.title)}</span>
    </button>
  );
}

/** A record's taken-in lines as rows, by the id of the item each goes before. */
export function insideOf(r: TurnRecord): Map<number, ReactNode[]> {
  const out = new Map<number, ReactNode[]>();
  for (const { before, row } of r.inside ?? []) {
    const at = r.items[before]?.id;
    if (at == null) continue;
    const x = row as TaskCard | TimelineEntry;
    const nodes =
      'events' in x
        ? x.events.map((e) => <TaskRow key={`t:${e.key}`} e={e} />)
        : x.kind === 'item' && x.item.session
          ? [<RestartRow key={`s:${x.id}`} s={x.item.session} />]
          : [];
    out.set(at, [...(out.get(at) ?? []), ...nodes]);
  }
  return out;
}

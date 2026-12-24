// A request of the founder's that has ended: its mark, title, who ended it last, and the line it ended with.
import type { MouseEvent } from 'react';
import type { EndedRequest } from '@handline/client';
import { useNameOf } from '@handline/app-data';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { UnreadDot } from '#src/ui/Dot.tsx';
import { STATE } from '#src/ui/taskLook.tsx';

/** A click shows the task beside the list (onPick), else opens it the standard way; `fresh` is the New dot. */
export function EndedLine({ r, chosen, fresh, onPick }: { r: EndedRequest; chosen: boolean; fresh?: boolean; onPick?: () => void }) {
  const open = useOpenable(taskOf(r.task));
  const nameOf = useNameOf();
  const Mark = STATE[r.state].icon;
  const word = r.state === 'done' ? 'Done' : 'Discarded';
  return (
    <button
      type="button"
      {...open}
      onClick={(e: MouseEvent) => (onPick && !e.metaKey && !e.ctrlKey && !e.altKey ? onPick() : open.onClick(e))}
      className={`flex w-full gap-2.5 border-b border-border px-2 py-3 text-left ${chosen ? 'bg-selected' : 'hover:bg-hover/30'}`}
    >
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex min-w-0 items-baseline gap-2">
          <span className="grid h-lh w-4 shrink-0 self-start place-items-center text-muted">
            <Mark size={16} />
          </span>
          <span className="truncate font-medium text-fg">{r.title}</span>
          <span className="shrink-0 text-muted">{nameOf(r.by)}</span>
          <span className="ml-auto flex shrink-0 items-center gap-1.5 self-center pl-3 text-xs text-muted tabular-nums">
            {fresh && <UnreadDot label="New" />}
            <Ago at={r.at} />
          </span>
        </span>
        <span className="truncate text-muted">
          {r.line ? `${word} · ${r.line.replace(/\b[0-9a-f]{40}\b/g, (sha) => sha.slice(0, 8))}` : word}
        </span>
      </span>
    </button>
  );
}

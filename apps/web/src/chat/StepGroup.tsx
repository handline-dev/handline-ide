// A run of steps folded to one muted line that says what it did ("Ran 3 commands, edited 2 files +7 −3"); a click opens them as a bordered list.
import { DiffCount } from '#src/ui/DiffCount.tsx';
import type { TranscriptItem } from '@handline/client';
import { runningWords, stepsLine } from '@handline/app-core/chat';
import { ChevronRight } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Grow, GrowList } from '#src/ui/Grow.tsx';
import { Disclosure } from '#src/ui/Disclosure.tsx';
import { Spinner } from '#src/ui/Loading.tsx';

/** A running turn's own mark: a spinner, what it is doing, and its minutes. */
export function LiveLine({ words, minutes }: { words: string; minutes: string }) {
  return (
    <span className="flex min-w-0 items-center gap-2 py-1 text-muted">
      <Spinner />
      <span className="min-w-0 truncate">{words}</span>
      <span className="shrink-0 tabular-nums">· {minutes}</span>
    </span>
  );
}

export function StepGroup({
  items,
  rows,
  live,
  arrived,
}: {
  items: TranscriptItem[];
  rows: ReactNode;
  live?: string;
  /** Its steps came while the chat was on screen. */
  arrived: boolean;
}) {
  const add = items.reduce((s, i) => s + (i.added ?? 0), 0);
  const del = items.reduce((s, i) => s + (i.removed ?? 0), 0);
  // A group that comes while its turn runs grows in; one there when the chat opens, or an older page landing above, just shows.
  const [appear] = useState(!!live && arrived);
  return (
    <Grow appear={appear}>
      <Disclosure
        stick
        className="flex min-w-0 items-center gap-2 py-1 text-left text-muted hover:text-fg"
        summary={(open) => (
          <>
            {live && <Spinner />}
            <span className="min-w-0 truncate">{live ? runningWords(stepsLine(items)) : stepsLine(items)}</span>
            <DiffCount added={add} deleted={del} />
            {live && <span className="shrink-0 tabular-nums">· {live}</span>}
            <ChevronRight size={14} className={`shrink-0 transition-transform ${open ? 'rotate-90' : ''}`} />
          </>
        )}
      >
        <div className="mt-1 flex min-w-0 flex-col divide-y divide-border rounded-lg border border-border">
          <GrowList rowClassName="px-3 py-1.5">{rows}</GrowList>
        </div>
      </Disclosure>
    </Grow>
  );
}

// The agent's plan of this turn as one card in its chat: the steps in order, done ones ticked and muted, the one in hand turning with its
// time, the ones to come dashed. One card per plan: a later plan call of the turn changes this one in place.
import { CARD_BLOCK } from '#src/chat/cardBlock.ts';
import { agoOrDate } from '@handline/app-core/shared';
import type { TranscriptItem } from '@handline/client';
import { useNow } from '@handline/app-react';
import { Check } from 'lucide-react';
import { Spinner } from '#src/ui/Loading.tsx';

type Step = NonNullable<TranscriptItem['steps']>[number];

function Mark({ status }: { status: Step['status'] }) {
  if (status === 'completed')
    return (
      <span className="grid size-4 shrink-0 place-items-center rounded-full bg-muted text-bg" aria-label="Done">
        <Check size={10} strokeWidth={3} />
      </span>
    );
  if (status === 'in_progress') return <Spinner size={16} />;
  return <span className="size-4 shrink-0 rounded-full border border-dashed border-muted" aria-label="Later" />;
}

export function PlanCard({ item }: { item: TranscriptItem }) {
  const now = useNow();
  const steps = item.steps ?? [];
  return (
    <ol aria-label="Plan" className={`${CARD_BLOCK} flex flex-col gap-0.5 rounded-lg border border-border px-3 py-2 text-sm`}>
      {steps.map((s, i) => (
        <li key={i} className={`flex min-h-6 items-center gap-2 ${s.status === 'in_progress' ? 'text-fg' : 'text-muted'}`}>
          <Mark status={s.status} />
          <span className="min-w-0 flex-1">{s.text}</span>
          {s.status === 'in_progress' && item.started_at && (
            <span className="shrink-0 text-xs text-muted tabular-nums">{agoOrDate(item.started_at, now)}</span>
          )}
        </li>
      ))}
    </ol>
  );
}

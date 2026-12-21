// What a finished task changes for the founder (one line, Before, Now), and the agent's own note folded under it: one part for every
// place a Ready is read.
import type { TaskDetail } from '@handline/client';
import { useNameOf } from '@handline/app-data';
import { ChevronRight, ClipboardCheck } from 'lucide-react';
import type { ReactNode } from 'react';
import { Disclosure } from '#src/ui/Disclosure.tsx';

export type Summary = NonNullable<NonNullable<TaskDetail['review']>['summary']>;

export function SummaryLines({ summary, lead }: { summary: Summary; lead?: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5 text-sm">
      <p className="font-medium text-fg">
        {lead}
        {summary.line}
      </p>
      <dl className="grid gap-x-6 gap-y-0.5" style={{ gridTemplateColumns: 'auto 1fr' }}>
        <dt className="text-muted">Before</dt>
        <dd className="text-fg">{summary.before}</dd>
        {summary.why ? (
          <>
            <dt className="text-muted">Why</dt>
            <dd className="text-fg">{summary.why}</dd>
          </>
        ) : null}
        <dt className="text-muted">Now</dt>
        <dd className="text-fg">{summary.now}</dd>
      </dl>
    </div>
  );
}

/** The agent's note, closed under a muted line. */
export function AgentNotes({ who, children }: { who: string; children: ReactNode }) {
  const nameOf = useNameOf();
  return (
    <Disclosure
      className="flex items-center gap-1 self-start py-1 text-sm text-muted hover:text-fg"
      summary={(open) => (
        <>
          <ChevronRight size={14} className={`transition-transform ${open ? 'rotate-90' : ''}`} />
          <ClipboardCheck size={14} />
          Report from {nameOf(who)}
        </>
      )}
    >
      <div className="pt-1">{children}</div>
    </Disclosure>
  );
}

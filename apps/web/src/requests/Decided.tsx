// Requests' Decided: the founder's decisions, newest first.
import type { ReactNode } from 'react';
import type { RequestsDecision } from '@handline/client';
import { useNameOf } from '@handline/app-data';
import { ChevronRight } from 'lucide-react';
import { UnreadDot } from '#src/ui/Dot.tsx';
import { Button } from '#src/ui/Button.tsx';
import { usePersisted } from '#src/persist/kv.ts';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { showMoreDecided } from '#src/requests/data.ts';
import { DecidedLine, DecidedProposal, DecidedWarningLine, type DecidedWarning } from '#src/requests/DecidedRows.tsx';
import { Rows, Section } from '#src/requests/Sections.tsx';

/** What the founder decided, newest first, as requests.view lays it out: a task's question, their answer and what came of it, a
 *  proposal they settled, or a warning they answered. Show more asks for ten more. */
export function Decided({
  items,
  more,
  painted,
  onPick,
  onPickProposal,
  paintedProposal,
  onPickWarning,
  paintedWarning,
  word,
}: {
  items: RequestsDecision[];
  more: boolean;
  painted: (task: number) => boolean;
  onPick?: (task: number) => void;
  onPickProposal?: (id: number) => void;
  paintedProposal: (id: number) => boolean;
  onPickWarning?: (w: DecidedWarning) => void;
  paintedWarning: (w: DecidedWarning) => boolean;
  word?: ReactNode;
}) {
  const nameOf = useNameOf();
  // Folded at start: what he decided is behind one click, the choice kept.
  const shut = false;
  const [open, setOpen] = usePersisted('requests/decided-open', shut);
  const keep = useKeepPlace(open);
  const fresh = items.some((d) => d.new);
  // Another cluster's decisions show only when there are some, under a heading with its name.
  if (!items.length) return word ? null : <Section title="Decided" rows={[]} empty="Nothing decided yet." />;
  return (
    <section className="flex flex-col">
      <h2 className="sticky top-0 z-20 flex min-h-9 items-center justify-between gap-2 border-b border-border bg-bg px-2 text-sm font-medium text-fg">
        <button type="button" {...keep} aria-expanded={open} onClick={() => setOpen(!open)} className="flex min-w-0 items-center gap-1.5">
          <ChevronRight size={14} aria-hidden className={`shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />
          Decided
          <span className="text-muted">{items.length}</span>
          {!open && fresh && <UnreadDot label="New" />}
        </button>
        {word}
      </h2>
      {open && (
        <Rows>
          {items.map((d) =>
            d.task ? (
              <DecidedLine
                key={`task:${d.task.id}`}
                t={d.task}
                who={nameOf(d.task.to)}
                chosen={painted(d.task.id)}
                fresh={d.new}
                onPick={onPick && (() => onPick(d.task!.id))}
              />
            ) : d.proposal ? (
              <DecidedProposal
                key={`hr:${d.proposal.id}`}
                x={d.proposal}
                chosen={paintedProposal(d.proposal.id)}
                onPick={onPickProposal && (() => onPickProposal(d.proposal!.id))}
              />
            ) : d.warning ? (
              <DecidedWarningLine
                key={`wa:${d.warning.id}@${d.at}`}
                w={d.warning}
                chosen={paintedWarning(d.warning)}
                onPick={onPickWarning && (() => onPickWarning(d.warning!))}
              />
            ) : null,
          )}
        </Rows>
      )}
      {open && more && (
        <Button variant="ghost" className="mt-2 self-center" onClick={showMoreDecided}>
          Show more
        </Button>
      )}
    </section>
  );
}

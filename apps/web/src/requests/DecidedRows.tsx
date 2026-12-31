import { UnreadDot } from '#src/ui/Dot.tsx';
// Requests' Decided rows: a task the founder answered, a proposal they settled, and a warning they dismissed.
import type { MouseEvent } from 'react';
import { Bell, Check, Lightbulb, ListChecks, Minus, Undo2, X } from 'lucide-react';
import type { Proposal, RequestsDecision } from '@handline/client';
import { runOutcome } from '@handline/app-core/shared';
import { RunMark } from '#src/chat/RunMark.tsx';
import { decidedSaid, proposalSaid, useNameOf, useProposalWords } from '@handline/app-data';
import { chatOf, taskOf } from '#src/layout/kinds.tsx';
import { WARN } from '#src/requests/warnings.ts';
import { useOpenable } from '#src/layout/openable.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { usePreview } from '#src/ui/refs.tsx';
import { ByComment, byComment } from '#src/requests/ByComment.tsx';

type DecidedTask = NonNullable<RequestsDecision['task']>;
export type DecidedWarning = NonNullable<RequestsDecision['warning']>;

/** A proposal the founder answered, drawn as a task decision is: what it asked, the answer, and when. A click shows it beside the
 *  list (onPick), else opens the asking agent's chat. */
export function DecidedProposal({ x, chosen, onPick }: { x: Proposal; chosen: boolean; onPick?: () => void }) {
  const nameOf = useNameOf();
  const preview = usePreview();
  const words = useProposalWords();
  const asker = x.requested_by ?? x.agent;
  const open = useOpenable(chatOf(asker));
  const said = proposalSaid(x, preview);
  const Mark = said?.mark === 'ok' ? Check : said?.mark === 'denied' ? X : Minus;
  // A command he ran says how it ended, not that he allowed it.
  const ran = x.run?.state && x.state === 'approved' ? runOutcome(x) : null;
  const ranSaid = [ran?.word, ran?.why].filter(Boolean).join(' · ');
  return (
    <button
      type="button"
      data-enter-row
      {...open}
      onClick={(e: MouseEvent) => (onPick && !e.metaKey && !e.ctrlKey && !e.altKey ? onPick() : open.onClick(e))}
      className={`flex w-full gap-2.5 border-b border-border px-2 py-3 text-left ${chosen ? 'bg-selected' : 'hover:bg-hover/30'}`}
    >
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex min-w-0 items-baseline gap-2">
          <span className="grid h-lh w-4 shrink-0 self-start place-items-center text-muted">
            <Lightbulb size={16} />
          </span>
          <span className="truncate font-medium text-fg">{words.decided(x)}</span>
          <span className="shrink-0 text-muted">{nameOf(asker)}</span>
          <span className="ml-auto shrink-0 pl-3 text-xs text-muted tabular-nums">
            <Ago at={x.settled!} />
          </span>
        </span>
        {ran ? (
          <span className="flex min-w-0 items-center gap-1.5 text-muted">
            <RunMark mark={ran.mark} />
            <span title={ran.why ? ranSaid : ran.title} className="truncate">
              {ranSaid}
            </span>
          </span>
        ) : byComment(x) ? (
          <ByComment p={x} />
        ) : (
          said && (
            <span className="flex min-w-0 items-center gap-1.5 text-muted">
              <Mark size={14} className={`shrink-0 ${said.mark === 'ok' ? 'text-success' : ''}`} />
              <span className="truncate">{said.line}</span>
            </span>
          )
        )}
      </span>
    </button>
  );
}

/** A decision: a click shows its task beside the list as a Your turn row does (onPick), else opens it the standard way. */
export function DecidedLine({
  t,
  who,
  chosen,
  fresh,
  onPick,
}: {
  t: DecidedTask;
  who: string;
  chosen: boolean;
  /** Ended after the founder last opened it: the same dot as a new Your turn row. */
  fresh?: boolean;
  onPick?: () => void;
}) {
  const open = useOpenable(taskOf(t.id));
  const preview = usePreview();
  const said = decidedSaid(t, preview);
  return (
    <button
      type="button"
      data-enter-row
      {...open}
      onClick={(e: MouseEvent) => (onPick && !e.metaKey && !e.ctrlKey && !e.altKey ? onPick() : open.onClick(e))}
      className={`flex w-full gap-2.5 border-b border-border px-2 py-3 text-left ${chosen ? 'bg-selected' : 'hover:bg-hover/30'}`}
    >
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex min-w-0 items-baseline gap-2">
          <span className="grid h-lh w-4 shrink-0 self-start place-items-center text-muted">
            <ListChecks size={16} />
          </span>
          <span className="truncate font-medium text-fg">{t.title}</span>
          <span className="shrink-0 text-muted">{who}</span>
          <span className="ml-auto flex shrink-0 items-center gap-1.5 self-center pl-3 text-xs text-muted tabular-nums">
            {fresh && <UnreadDot label="New" />}
            <Ago at={t.decided.at} />
          </span>
        </span>
        <span className="flex min-w-0 items-center gap-1.5 text-muted">
          {said.ok !== undefined &&
            (said.ok ? <Check size={14} className="shrink-0 text-success" /> : <Undo2 size={14} className="shrink-0" />)}
          <span className="truncate">{said.line}</span>
        </span>
      </span>
    </button>
  );
}

/** A warning the founder dismissed: its title, and when. */
export function DecidedWarningLine({ w }: { w: DecidedWarning }) {
  const W = WARN[w.id.split(':')[0] as keyof typeof WARN] ?? Bell;
  const body = (
    <span className="flex min-w-0 flex-1 flex-col gap-0.5">
      <span className="flex min-w-0 items-baseline gap-2">
        <span className="grid h-lh w-4 shrink-0 self-start place-items-center text-muted">
          <W size={16} />
        </span>
        <span className="truncate font-medium text-fg">{w.title}</span>
        <span className="ml-auto shrink-0 pl-3 text-xs text-muted tabular-nums">
          <Ago at={w.at} />
        </span>
      </span>
      <span className="truncate text-muted">Dismissed</span>
    </span>
  );
  return <div className="flex w-full gap-2.5 border-b border-border px-2 py-3 text-left">{body}</div>;
}

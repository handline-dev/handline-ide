import { UnreadDot } from '#src/ui/Dot.tsx';
// Requests' Decided rows: a task the founder answered, a proposal they settled, and a warning they answered.
import type { MouseEvent } from 'react';
import { Bell, Lightbulb, ListChecks } from 'lucide-react';
import type { Proposal, RequestsDecision } from '@handline/client';
import { decidedTitle, plainRefs, previewText } from '@handline/app-core';
import { useDirectory, useNameOf } from '@handline/app-data';
import { chatOf, offerOf, taskOf } from '#src/layout/kinds.tsx';
import { WARN } from '#src/requests/warnings.ts';
import { useOpenable } from '#src/layout/openable.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { usePreview } from '#src/ui/refs.tsx';

type DecidedTask = NonNullable<RequestsDecision['task']>;
export type DecidedWarning = NonNullable<RequestsDecision['warning']>;

const ANSWER: Record<string, string> = { approved: 'Allowed', rejected: 'Denied', apply_failed: 'Allowed, not applied' };

/** A proposal the founder answered, drawn as a task decision is: what it asked, the answer, and when. A click shows it beside the
 *  list (onPick), else opens the asking agent's chat. */
export function DecidedProposal({ x, chosen, onPick }: { x: Proposal; chosen: boolean; onPick?: () => void }) {
  const nameOf = useNameOf();
  const dir = useDirectory();
  const asker = x.requested_by ?? x.agent;
  const open = useOpenable(chatOf(asker));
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
            <Lightbulb size={16} />
          </span>
          <span className="truncate font-medium text-fg">{decidedTitle(x, nameOf, (t) => plainRefs(dir, t))}</span>
          <span className="shrink-0 text-muted">{nameOf(asker)}</span>
          <span className="ml-auto shrink-0 pl-3 text-xs text-muted tabular-nums">
            <Ago at={x.settled!} />
          </span>
        </span>
        <span className="truncate text-muted">
          You {ANSWER[x.state] ?? x.state}
          {x.note ? ` “${previewText(dir, x.note)}”` : ''}
        </span>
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
  const after = t.state === 'done' ? 'done' : t.state === 'discarded' ? 'discarded' : `${who} is on it`;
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
            <ListChecks size={16} />
          </span>
          <span className="shrink-0 text-muted tabular-nums">T{t.id}</span>
          <span className="truncate font-medium text-fg">{t.title}</span>
          <span className="shrink-0 text-muted">{who}</span>
          <span className="ml-auto flex shrink-0 items-center gap-1.5 self-center pl-3 text-xs text-muted tabular-nums">
            {fresh && <UnreadDot label="New" />}
            <Ago at={t.decided.at} />
          </span>
        </span>
        <span className="truncate text-muted">
          You “{preview(t.decided.answer)}” → {after}
        </span>
      </span>
    </button>
  );
}

export const SAID: Record<DecidedWarning['answer'], string> = { dismissed: 'Dismissed', yes: 'said Yes', not_now: 'said Not now' };

/** A warning the founder answered: its title, their answer, and when. A step-down offer shows beside the list as they answered it
 *  (onPick), else opens its page; another warning has nothing more to show. */
export function DecidedWarningLine({ w, chosen, onPick }: { w: DecidedWarning; chosen: boolean; onPick?: () => void }) {
  const r = w.review;
  const open = useOpenable(r ? offerOf(r.agent, r.work) : null);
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
      <span className="truncate text-muted">You {SAID[w.answer]}</span>
    </span>
  );
  const line = 'flex w-full gap-2.5 border-b border-border px-2 py-3 text-left';
  if (!r) return <div className={line}>{body}</div>;
  return (
    <button
      type="button"
      {...open}
      onClick={(e: MouseEvent) => (onPick && !e.metaKey && !e.ctrlKey && !e.altKey ? onPick() : open.onClick(e))}
      className={`${line} ${chosen ? 'bg-selected' : 'hover:bg-hover/30'}`}
    >
      {body}
    </button>
  );
}

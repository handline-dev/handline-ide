// At the end of a chat whose agent asked the founder for something (a proposal: change a file or a setting): what it
// asks, why, exactly what changes (the command, each change's lines, a file's text before and after), and Deny or Run here, the same
// answers its Requests row gives. Once answered here, the card turns into how it ended.
import { Refs } from '#src/ui/refs.tsx';
import { groupSameChange, plainRefs, proposalTitle } from '@handline/app-core';
import { useDirectory, useNameOf, useProposals, useRead } from '@handline/app-data';
import type { PendingRequest, Proposal } from '@handline/client';
import { GroupAnswers, GroupRows, useLeftOut } from '#src/chat/ProposalGroup.tsx';
import { Ban, CircleCheck, CircleX, Lightbulb, Minus } from 'lucide-react';
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion';
import { useState, type ReactNode } from 'react';
import { Grow } from '#src/ui/Grow.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { instant, spring } from '#src/motion.ts';
import { ChangeRows } from '#src/requests/ChangeRows.tsx';
import { CommandText } from '#src/ui/CommandText.tsx';
import { TextDiff } from '#src/requests/ProposalView.tsx';
import { TurnQuick } from '#src/requests/TurnQuick.tsx';

export function ProposalCards({ agent }: { agent: string }) {
  const listed = useProposals().data?.proposals ?? [];
  const asked = (id: string) => listed.find((x) => String(x.id) === id && x.requested_by === agent);
  const turns = useRead('requests.pending', {}).data?.answer.filter((x) => x.source === 'proposal' && x.id && asked(x.id)) ?? [];
  const nameOf = useNameOf();
  // A command to run is drawn where it was asked, among the chat's lines (Rows).
  const { left, toggle } = useLeftOut();
  const waiting = turns.map((t) => ({ t, p: asked(t.id!)! })).filter((x) => x.p.kind !== 'run');
  // A card seen waiting here stays once answered, turned into its result; one answered before the chat opened is not drawn.
  const [seen, setSeen] = useState<Map<number, PendingRequest>>(() => new Map());
  if (waiting.some((x) => !seen.has(x.p.id))) setSeen(new Map([...seen, ...waiting.map((x) => [x.p.id, x.t] as const)]));
  const shown = [...seen].flatMap(([id, t]) => {
    const p = listed.find((x) => x.id === id);
    return p ? [{ t, p }] : [];
  });
  const groups = groupSameChange(shown.map((x) => ({ ...x.p, turn: x.t })))
    .map((g) => g.sort((a, b) => a.id - b.id))
    .sort((a, b) => a[0].id - b[0].id);
  // Oldest first and keyed by it, so one more joining grows in at the bottom of the same card.
  return (
    <>
      {groups.map((g) => (
        <Card
          key={g[0].id}
          group={g}
          answered={g.every((x) => x.state !== 'open' && !waiting.some((w) => w.p.id === x.id))}
          left={left}
          toggle={toggle}
          title={proposalTitle(
            g.length > 1 ? { ...g[0], kind: 'bundle', changes: g.map((x) => ({ kind: 'settings', agent: x.agent })) } : g[0],
            nameOf,
          )}
        />
      ))}
    </>
  );
}

type CardProps = {
  group: (Proposal & { turn: PendingRequest })[];
  /** None of its proposals waits on the founder any more. */
  answered: boolean;
  title: string;
  left: Set<number>;
  toggle: (id: number) => void;
};

// The boxes left out live above the cards, by proposal, so a card rebuilt when its oldest leaves keeps them.
// Answered, the same card folds its body away and its lightbulb turns into the outcome.
function Card({ group, answered, title, left, toggle }: CardProps) {
  const p = group[0];
  const end = answered ? outcome(group) : null;
  return (
    <div data-proposal={p.id} className="my-2 flex flex-col rounded-lg border border-border p-3 text-sm">
      <div className="flex gap-2.5">
        <Swap k={end?.mark ?? 'ask'} className="mt-0.5">
          {end ? <end.Icon size={16} className={end.tone} /> : <Lightbulb size={16} className="text-warning" />}
        </Swap>
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <p className="font-medium text-fg">{title}</p>
          <AnimatePresence initial={false}>
            {end && (
              <Grow key="end">
                <p className="text-muted">
                  You {end.word}
                  {p.settled && (
                    <>
                      {' · '}
                      <Ago at={p.settled} />
                    </>
                  )}
                </p>
              </Grow>
            )}
            {!end && p.reason && (
              <Grow key="why" appear={false}>
                <p className="text-muted">
                  <Refs text={p.reason} />
                </p>
              </Grow>
            )}
          </AnimatePresence>
        </div>
      </div>
      <AnimatePresence initial={false}>
        {!end && (
          <Grow key="ask" appear={false} className="flex flex-col gap-3 pt-3">
            {group.length > 1 ? <GroupRows group={group} left={left} toggle={toggle} /> : <Changes p={p} />}
            <div className="flex justify-end gap-2 max-sm:*:flex-1">
              {group.length > 1 ? <GroupAnswers group={group} left={left} /> : <TurnQuick p={p.turn} />}
            </div>
          </Grow>
        )}
      </AnimatePresence>
    </div>
  );
}

/** How a card's proposals ended: allowed when any was, else how the first ended. */
function outcome(group: Proposal[]) {
  const allowed = group.filter((x) => x.state === 'approved').length;
  if (allowed) return { mark: 'ok', Icon: CircleCheck, tone: 'text-success', word: group.length > 1 ? `allowed ${allowed}` : 'allowed' };
  const s = group[0].state;
  if (s === 'rejected') return { mark: 'denied', Icon: Ban, tone: 'text-muted', word: 'denied' };
  if (s === 'apply_failed') return { mark: 'fail', Icon: CircleX, tone: 'text-danger', word: 'allowed, not applied' };
  return { mark: 'other', Icon: Minus, tone: 'text-muted', word: s === 'withdrawn' ? 'did not answer: withdrawn' : s };
}

/** One mark that turns into another: the old one shrinks away as the new one grows in its place. */
function Swap({ k, className, children }: { k: string; className?: string; children: ReactNode }) {
  const still = useReducedMotion();
  return (
    <span className={`grid size-4 shrink-0 *:col-start-1 *:row-start-1 ${className ?? ''}`}>
      <AnimatePresence initial={false}>
        <motion.span
          key={k}
          initial={{ scale: 0.4, opacity: 0 }}
          animate={{ scale: 1, opacity: 1 }}
          exit={{ scale: 0.4, opacity: 0 }}
          transition={still ? instant : spring}
          className="grid place-items-center"
        >
          {children}
        </motion.span>
      </AnimatePresence>
    </span>
  );
}

/** Each change a yes makes, full width: a file's text before and after, any other its own lines. */
function Changes({ p }: { p: Proposal }) {
  const nameOf = useNameOf();
  const dir = useDirectory();
  const steps = p.changes?.length ? p.changes : [{ kind: p.kind ?? '', agent: p.agent, diff: p.diff }];
  return (
    <div className="flex flex-col gap-2">
      {steps.map((c, i) =>
        c.after != null ? (
          <div key={i} className="flex flex-col gap-1">
            <p className="text-xs text-muted">
              {nameOf(c.agent)}'s {c.file}: removed lines in red, added in green
            </p>
            <TextDiff before={c.before ?? ''} after={c.after} />
          </div>
        ) : c.kind === 'run' ? (
          // The command as it will run, whole, and the folder it runs in; the words of the change when the daemon sends no run.
          <CommandText
            key={i}
            text={
              p.run?.command ??
              plainRefs(dir, c.diff)
                .split('\n')
                .filter((l) => l.trim())
                .join('\n')
            }
            folder={p.run?.cwd}
          />
        ) : (
          <ChangeRows key={i} diff={plainRefs(dir, c.diff)} kind={c.kind} place={c.kind === 'rules' ? c.agent : undefined} />
        ),
      )}
    </div>
  );
}

// At the end of a chat whose agent asked the founder for something (a proposal: change a file or a setting): what it
// asks, why, exactly what changes (the command, each change's lines, a file's text before and after), and Deny or Run here, the same
// answers its Requests row gives. Once answered here, the card turns into how it ended.
import { CARD_BLOCK } from '#src/chat/cardBlock.ts';
import { Refs } from '#src/ui/refs.tsx';
import { byCreated, groupSameChange } from '@handline/app-core/chat';
import { secretVerb } from '@handline/app-core/requests';
import { useProposals, useProposalWords, useRead, useRequests } from '@handline/app-data';
import type { Proposal } from '@handline/client';
import { NewTeamCard, NewTeamLoading } from '#src/chat/NewTeamCard.tsx';
import { GroupAnswers, GroupRows, useLeftOut } from '#src/chat/ProposalGroup.tsx';
import { Ban, ChevronRight, CircleCheck, Minus } from 'lucide-react';
import { KindIcon, kindOf } from '#src/requests/KindIcon.tsx';
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion';
import { Fragment, useState, type ReactNode } from 'react';
import { Grow } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { instant, spring } from '#src/motion.ts';
import { ProposalSteps, useWorktreeAnswers, worktreesOf } from '#src/requests/ProposalSteps.tsx';
import { ProposalAnswers } from '#src/requests/TurnQuick.tsx';
import { SecretTags } from '#src/requests/SecretTags.tsx';
import { InRequests } from '#src/chat/InRequests.tsx';
import { SandboxChoices, sandboxWords } from '#src/requests/SandboxChoices.tsx';
import { ByComment, byComment } from '#src/requests/ByComment.tsx';

/** The agent's proposal cards and when the newest was asked: the chat draws them there, so a line said after them comes below. `since`:
 *  when the person last wrote in this chat (ms); one settled after it still shows how it ended, as a run request does. */
export function useProposalCards(agent: string, since: number): { at: string | null; node: ReactNode } {
  const listed = useProposals().data?.proposals ?? [];
  const asked = (id: string) => listed.find((x) => String(x.id) === id && x.requested_by === agent);
  const turns = useRequests().turn.filter((x) => x.source === 'proposal' && x.id && asked(x.id));
  const words = useProposalWords();
  // A command to run is drawn where it was asked, among the chat's lines (Rows).
  const { left, toggle } = useLeftOut();
  const waiting = turns.map((t) => ({ t, p: asked(t.id!)! })).filter((x) => x.p.kind !== 'run');
  // A card seen waiting here stays once answered, turned into its result.
  const [seen, setSeen] = useState<Set<number>>(() => new Set());
  if (waiting.some((x) => !seen.has(x.p.id))) setSeen(new Set([...seen, ...waiting.map((x) => x.p.id)]));
  const settledSince = (p: Proposal) => Number.isFinite(since) && !!p.settled && Date.parse(p.settled) > since;
  const settled = listed.filter((p) => p.requested_by === agent && p.kind !== 'run' && !seen.has(p.id) && settledSince(p));
  // Oldest first and keyed by it, so one more joining grows in at the bottom of the same card.
  const cards = [...listed.filter((p) => seen.has(p.id)), ...settled];
  const groups = groupSameChange(byCreated(cards));
  // A lead reading what it carried shows the new team's card loading, until its members are proposed.
  const reading = !!useRead('workspaces.list', {}).data?.workspaces.some((w) => w.lead === agent && w.bringing_in);
  const at = cards.reduce<string | null>((a, c) => (a === null || c.created > a ? c.created : a), null);
  const node = (
    <Fragment key="proposals">
      {reading && !groups.some((g) => g[0].kind === 'add') && <NewTeamLoading />}
      {groups.map((g) => {
        const answered = g.every((x) => x.state !== 'open' && !waiting.some((w) => w.p.id === x.id));
        return g.length > 1 && g[0].kind === 'add' && !answered ? (
          <NewTeamCard key={g[0].id} group={g} left={left} toggle={toggle} />
        ) : (
          <Card
            key={g[0].id}
            group={g}
            answered={answered}
            left={left}
            toggle={toggle}
            title={words.title(
              g.length > 1 ? { ...g[0], kind: 'bundle', changes: g.map((x) => ({ kind: 'settings', agent: x.agent })) } : g[0],
              { chatOf: agent },
            )}
          />
        );
      })}
    </Fragment>
  );
  return { at, node };
}

type CardProps = {
  group: Proposal[];
  /** None of its proposals waits on the founder any more. */
  answered: boolean;
  title: string;
  left: Set<number>;
  toggle: (id: number) => void;
};

// The boxes left out live above the cards, by proposal, so a card rebuilt when its oldest leaves keeps them.
// Answered, the same card folds its steps away and its lightbulb turns into the outcome; its header opens them again, read only.
function Card({ group, answered, title, left, toggle }: CardProps) {
  const p = group[0];
  const end = answered ? outcome(group) : null;
  const answers = useWorktreeAnswers();
  const [open, setOpen] = useState(false);
  const keep = useKeepPlace(open);
  const [whole, setWhole] = useState(false);
  const head = (
    <div className="flex gap-2.5">
      <Swap k={end?.mark ?? 'ask'} className="mt-0.5">
        {end ? <end.Icon size={16} className={end.tone} /> : <KindIcon kind={group.length === 1 ? kindOf(p) : undefined} />}
      </Swap>
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1 font-medium text-fg">
          {group.length === 1 && p.sandbox ? `${sandboxWords(p.sandbox).verb} ${sandboxWords(p.sandbox).value}`.trim() : title}
          {!end && <SecretTags p={p} />}
        </p>
        <AnimatePresence initial={false}>
          {end && (
            <Grow key="end">
              <p className="text-muted">
                {group.length === 1 && byComment(p) ? <ByComment p={p} /> : `You ${end.word}`}
                {p.settled && (
                  <>
                    {' · '}
                    <Ago at={p.settled} />
                  </>
                )}
              </p>
            </Grow>
          )}
          {/* Saw says the grounds of a team proposal in its own rows, in the reason's place. */}
          {!end && p.reason && !p.saw?.length && (
            <Grow key="why" appear={false}>
              <button
                type="button"
                onClick={() => setWhole(!whole)}
                className={`mt-1 border-l-2 border-border pl-3 text-left text-fg ${whole ? '' : 'line-clamp-2'}`}
              >
                <Refs text={p.reason} />
              </button>
            </Grow>
          )}
        </AnimatePresence>
      </div>
      {!end && <InRequests className="mt-0.5 self-start" />}
      {end && <ChevronRight size={14} className={`mt-1 shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />}
    </div>
  );
  return (
    <div data-proposal={p.id} className={`${CARD_BLOCK} flex flex-col rounded-lg border border-border p-3 text-sm`}>
      {end ? (
        <button type="button" aria-expanded={open} {...keep} onClick={() => setOpen(!open)} className="text-left">
          {head}
        </button>
      ) : (
        head
      )}
      <AnimatePresence initial={false}>
        {!end && (
          <Grow key="ask" appear={false} className="flex flex-col gap-3 pt-2 pl-6.5">
            {group.length > 1 ? (
              <GroupRows group={group} left={left} toggle={toggle} />
            ) : (
              !p.sandbox && <ProposalSteps p={p} answers={answers} />
            )}
            {group.length === 1 && p.sandbox ? (
              <SandboxChoices p={{ ...p, sandbox: p.sandbox }} />
            ) : (
              <div className="flex justify-end gap-2 max-sm:*:flex-1">
                {group.length > 1 ? (
                  <GroupAnswers group={group} left={left} />
                ) : p.kind === 'secret' ? null : (
                  <ProposalAnswers id={p.id} kind={p.kind} worktrees={worktreesOf(p, answers)} refusalOnRow place={p.hang?.place} />
                )}
              </div>
            )}
          </Grow>
        )}
        {end && open && (
          <Grow key="what" className="flex flex-col pt-2 pl-6.5">
            {group.map((x) => (
              <ProposalSteps key={x.id} p={x} ended={x.state === 'approved' ? 'done' : 'not_run'} />
            ))}
          </Grow>
        )}
      </AnimatePresence>
    </div>
  );
}

/** How a card's proposals ended: allowed when any was, else how the first ended. */
function outcome(group: Proposal[]) {
  const allowed = group.filter((x) => x.state === 'approved').length;
  const ask = group[0].kind === 'secret' ? group[0].secret : undefined;
  const deleted = !!ask && secretVerb(ask) === 'delete';
  const grant = group[0].sandbox?.grant;
  const done = deleted ? 'deleted' : ask ? 'saved' : grant === 'once' ? 'allowed once' : grant === 'always' ? 'always allowed' : 'allowed';
  if (allowed) return { mark: 'ok', Icon: CircleCheck, tone: 'text-success', word: group.length > 1 ? `${done} ${allowed}` : done };
  const s = group[0].state;
  if (s === 'rejected') return { mark: 'denied', Icon: Ban, tone: 'text-muted', word: 'denied' };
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

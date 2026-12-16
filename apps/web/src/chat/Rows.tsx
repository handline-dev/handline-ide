// A chat's rows, from its messages and transcript to what is drawn: the live stream and a found message's window draw the same lines.
import {
  asksAsSteps,
  chatRows,
  chatView,
  drawsNothing,
  dropFirstSession,
  noMessageYet,
  type ChatRow,
  type ChatSource,
} from '@handline/app-core/chat';
import { foldBash } from '@handline/app-core/shared';
import { useAgentDetail, useNameOf, useProposals } from '@handline/app-data';
import type { Proposal, Task } from '@handline/client';
import { useMe } from '@handline/app-react';
import type { ReactNode } from 'react';
import { motion } from 'framer-motion';
import { moveNoteAfter } from '#src/chat/agent/AccountSwitch.tsx';
import { ChatLine, type Reply } from '#src/chat/ChatLine.tsx';
import { RunAsk } from '#src/chat/RunAsk.tsx';
import { ChatTasks, TaskActivity } from '#src/chat/TaskActivity.tsx';
import { StepRows } from '#src/chat/StepRows.tsx';
import { insideOf } from '#src/chat/InsideLine.tsx';
import { TurnRecord } from '#src/chat/TurnRecord.tsx';
import { fade } from '#src/motion.ts';

const NO_RUNS: Proposal[] = [];

/** The lines of `agent`'s chat as it draws them, grouped only inside each part; `tasks` the rows of the tasks they name. */
export function useChatRows(source: ChatSource & { tasks: readonly Task[] }, agent: string) {
  const nameOf = useNameOf();
  const me = useMe();
  // The lines the daemon lists for this chat, drawn by its own rules (mine): no tool lines; what the agent says to other agents shows as quiet lines.
  // A command it asked the person to run stays where it was asked, Run and Deny on it until answered, then how it ended.
  const proposals = useProposals().data?.proposals;
  const runs = (proposals ?? NO_RUNS).filter((p) => p.kind === 'run' && p.requested_by === agent);
  const view = chatView(source, agent, { asked: runs, steps: true });
  const { entries, bash } = foldBash(dropFirstSession(view.entries, { older: view.older }));
  return {
    entries,
    /** What each ! line ran and printed, by its message. */
    bash,
    rows: chatRows({ entries: asksAsSteps(entries, me), agent, me, nameOf }),
    /** Nothing said yet in this chat: it opens on its headline. */
    opening: !view.older && noMessageYet(entries),
    tasks: source.tasks,
    me,
  };
}

/** Whether a row draws something: cards with only such rows between them look as one block. */
const drawn = (r: ChatRow) => 'events' in r || r.kind === 'record' || !drawsNothing(r);

/** For each row, whether the row drawn above it and the one drawn below it are cards. */
function joinedCards(rows: ChatRow[]): { above: boolean; below: boolean }[] {
  const shown = rows.flatMap((r, i) => (drawn(r) ? [i] : []));
  const out = rows.map(() => ({ above: false, below: false }));
  shown.forEach((i, n) => {
    const next = shown[n + 1];
    if (next !== undefined && 'events' in rows[i] && 'events' in rows[next]) {
      out[i].below = true;
      out[next].above = true;
    }
  });
  return out;
}

/** The rows drawn. Task notices in a row are one card, as the live task card is (TaskActivity). Only rows after `known` fade in: an
 * older page lands as one still block. Without `onReply` a line offers no reply (a window that has no box to write in). */
export function ChatRows({
  lines,
  agent,
  known = Infinity,
  onReply,
  live,
  cards,
}: {
  lines: ReturnType<typeof useChatRows>;
  /** Cards drawn where `at` falls among the rows, after every row said before it. */
  cards?: { at: string | null; node: ReactNode };
  /** While a turn runs, its minutes, shown on the last row when that row is the turn's record. */
  live?: string;
  agent: string;
  known?: number;
  onReply?: (r: Reply) => void;
}) {
  const { rows, bash, me } = lines;
  const joined = joinedCards(rows);
  // A Chat agent has no terminal: its chat shows every step, not one folded line.
  const steps = useAgentDetail(agent).data?.settings?.session_mode_in_force === 'chat';
  const cardsAt = cards?.at;
  const after = cardsAt ? rows.findIndex((r) => ('events' in r ? (r.events.at(-1)?.at ?? '') : r.at) > cardsAt) : -1;
  return (
    // No presence around the rows: a sent row's key changes when the daemon numbers it, and a presence would draw both for a frame.
    <>
      {rows.map((r, i, all) => [
        i === after && cards?.node,
        'events' in r ? (
          <motion.div
            key={r.id}
            data-id={r.key}
            data-top={r.events[0]?.key}
            initial={i <= known ? false : { opacity: 0 }}
            animate={{ opacity: 1 }}
            transition={fade}
            className="flex"
          >
            <ChatTasks.Provider value={lines.tasks}>
              <TaskActivity events={r.events} joined={joined[i]} />
            </ChatTasks.Provider>
          </motion.div>
        ) : r.kind === 'proposal' ? (
          <RunAsk key={`proposal:${r.id}`} p={r.proposal} at={r.at} />
        ) : r.kind === 'record' && steps ? (
          <StepRows
            key={`record:${r.id}`}
            agent={agent}
            items={r.items.filter((x) => !(x.kind === 'prompt' && x.open))}
            extra={insideOf(r)}
            live={i === all.length - 1 ? live : undefined}
            arrived={i > known}
          />
        ) : r.kind === 'record' ? (
          <TurnRecord key={`record:${r.id}`} agent={agent} r={r} fade={i > known} live={i === all.length - 1 ? live : undefined} />
        ) : (
          <ChatLine
            key={`${r.kind}:${r.id}`}
            e={r}
            agent={agent}
            me={me}
            onReply={onReply}
            bash={r.kind === 'message' ? bash.get(r.message.id) : undefined}
            moveNote={r.kind === 'item' && r.item.account_moved ? moveNoteAfter(all, i) : undefined}
            fade={i > known}
          />
        ),
      ])}
      {after < 0 && cards?.node}
    </>
  );
}

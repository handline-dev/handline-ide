// A chat's rows, from its messages and transcript to what is drawn: the live stream and a found message's window draw the same lines.
import {
  askAsStep,
  chatView,
  holdTopRecord,
  drawsNothing,
  foldBash,
  joinRuns,
  mergeRestarts,
  foldTurns,
  onePerTask,
  taskRuns,
  type ChatSource,
  type TaskEvent,
} from '@handline/app-core';
import { useAgentDetail, useNameOf, useProposals, useSeatsOf } from '@handline/app-data';
import type { Proposal } from '@handline/client';
import { useMe } from '@handline/app-react';
import { AnimatePresence, motion } from 'framer-motion';
import { moveNoteAfter } from '#src/chat/agent/AccountSwitch.tsx';
import { ChatLine, type Reply } from '#src/chat/ChatLine.tsx';
import { RunAsk } from '#src/chat/RunAsk.tsx';
import { TaskActivity } from '#src/chat/TaskActivity.tsx';
import { StepRows } from '#src/chat/StepRows.tsx';
import { insideOf } from '#src/chat/InsideLine.tsx';
import { TurnRecord } from '#src/chat/TurnRecord.tsx';
import { spring } from '#src/motion.ts';

const NO_EVENTS: TaskEvent[] = [];
const NO_RUNS: Proposal[] = [];

/** The lines of `agent`'s chat as it draws them: each task once, as a row where it first came up. `live`: the task changes heard since
 * the chat opened, which the live stream adds at its end. */
export function useChatRows(source: ChatSource, agent: string, live: TaskEvent[] = NO_EVENTS) {
  const nameOf = useNameOf();
  const me = useMe();
  const seats = useSeatsOf(agent);
  // Drawn by the chat's own rules (mine) whatever was read: what the agent says to other agents shows as quiet lines.
  // A command it asked the person to run stays where it was asked, Run and Deny on it until answered, then how it ended.
  const proposals = useProposals().data?.proposals;
  const runs = (proposals ?? NO_RUNS).filter((p) => p.kind === 'run' && p.requested_by === agent);
  const view = chatView(source, 'mine', agent, me, runs, true);
  const { entries, bash } = foldBash(view.entries);
  const tasked = onePerTask(taskRuns(foldTurns(entries.map(askAsStep)), agent, me, nameOf, live, seats));
  const quiet = (r: (typeof tasked)[number]) => !('events' in r) && r.kind !== 'record' && drawsNothing(r, agent, me, seats);
  const joined = joinRuns(
    tasked,
    quiet,
    (r) => 'events' in r || (r.kind === 'item' && !!r.item.session && r.item.session.cause !== 'move'),
    mergeRestarts,
  );
  const { rows, held } = holdTopRecord(joined, view.older, (r) => !('events' in r) && r.kind === 'record', quiet);
  return {
    entries,
    /** What each ! line ran and printed, by its message. */
    bash,
    rows,
    /** The top record is held back until the line above it is read: a skeleton stands in for it. */
    held,
    /** The words of each loaded message, for the line above a reply. */
    words: new Map(entries.flatMap((e) => (e.kind === 'message' ? [[e.message.id, e.message.body] as const] : []))),
    me,
  };
}

/** The rows drawn. Task notices in a row are one card, as the live task card is (TaskActivity). Only rows after `known` fade in: an
 * older page lands as one still block. Without `onReply` a line offers no reply (a window that has no box to write in). */
export function ChatRows({
  lines,
  agent,
  known = Infinity,
  onReply,
  live,
}: {
  lines: ReturnType<typeof useChatRows>;
  /** While a turn runs, its minutes, shown on the last row when that row is the turn's record. */
  live?: string;
  agent: string;
  known?: number;
  onReply?: (r: Reply) => void;
}) {
  const { rows, bash, words, me } = lines;
  // A Chat agent has no terminal: its chat shows every step, not one folded line.
  const steps = useAgentDetail(agent).data?.settings?.session_mode_in_force === 'chat';
  return (
    <AnimatePresence initial={false}>
      {rows.map((r, i, all) =>
        'events' in r ? (
          <motion.div
            key={r.id}
            data-id={r.key}
            initial={i <= known ? false : { opacity: 0 }}
            animate={{ opacity: 1 }}
            transition={spring}
            className="flex"
          >
            <TaskActivity events={r.events} />
          </motion.div>
        ) : r.kind === 'proposal' ? (
          <RunAsk key={`proposal:${r.id}`} p={r.proposal} who={agent} at={r.at} />
        ) : r.kind === 'record' ? (
          steps ? (
            <StepRows
              key={`record:${r.id}`}
              agent={agent}
              items={r.items.filter((x) => !(x.kind === 'prompt' && x.open))}
              extra={insideOf(r)}
              live={i === all.length - 1 ? live : undefined}
            />
          ) : (
            <TurnRecord key={`record:${r.id}`} agent={agent} r={r} fade={i > known} live={i === all.length - 1 ? live : undefined} />
          )
        ) : (
          <ChatLine
            key={`${r.kind}:${r.id}`}
            e={r}
            agent={agent}
            me={me}
            onReply={onReply}
            parentText={r.kind === 'message' && r.message.parent != null ? words.get(r.message.parent) : undefined}
            bash={r.kind === 'message' ? bash.get(r.message.id) : undefined}
            moveNote={r.kind === 'item' && r.item.account_moved ? moveNoteAfter(all, i) : undefined}
            fade={i > known}
          />
        ),
      )}
    </AnimatePresence>
  );
}

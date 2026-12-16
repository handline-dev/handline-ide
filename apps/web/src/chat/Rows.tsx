// A chat's rows drawn (useChatRows): the live stream and a found message's window draw the same lines.
import { useAgentDetail, type useChatRows } from '@handline/app-data';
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
  const { rows, bash, words, me } = lines;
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
              <TaskActivity events={r.events} />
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
            parentText={r.kind === 'message' && r.message.parent != null ? words.get(r.message.parent) : undefined}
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

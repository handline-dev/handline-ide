// A chat's rows drawn (useChatRows): the live stream and a found message's window draw the same lines.
import { useAgentDetail, type useChatRows } from '@handline/app-data';
import { drawsNothing, type ChatRow } from '@handline/app-core/chat';
import type { ReactNode } from 'react';
import { motion } from 'framer-motion';
import { moveNoteAfter } from '#src/chat/agent/AccountSwitch.tsx';
import { ChatLine, type Reply } from '#src/chat/ChatLine.tsx';
import { TypedAnswers } from '#src/chat/AnsweredLine.tsx';
import { RunAsk } from '#src/chat/RunAsk.tsx';
import { ChatTasks, TaskActivity } from '#src/chat/TaskActivity.tsx';
import { StepRows } from '#src/chat/StepRows.tsx';
import { insideOf } from '#src/chat/InsideLine.tsx';
import { TurnRecord } from '#src/chat/TurnRecord.tsx';
import { UnreadLine } from '#src/chat/UnreadLine.tsx';
import { fade } from '#src/motion.ts';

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
  unread,
}: {
  lines: ReturnType<typeof useChatRows>;
  /** Cards drawn where each `at` falls among the rows, after every row said before it; one with no `at` goes after all rows. */
  cards?: { at: string | null; node: ReactNode }[];
  /** While a turn runs, its minutes, shown on the last row when that row is the turn's record. */
  live?: string;
  /** The number of the message the unread line stands above. */
  unread?: number | null;
  agent: string;
  known?: number;
  onReply?: (r: Reply) => void;
}) {
  const { rows, bash, me } = lines;
  const joined = joinedCards(rows);
  const detail = useAgentDetail(agent).data;
  const steps = detail?.settings?.session_mode_in_force === 'chat' || detail?.kind?.startsWith('codex ');
  const rowAt = (r: ChatRow) => ('events' in r ? (r.events.at(-1)?.at ?? '') : r.at);
  const slots = (cards ?? []).map((c) => ({ node: c.node, after: c.at ? rows.findIndex((r) => rowAt(r) > c.at!) : -1 }));
  const typed = new Set(rows.flatMap((r) => ('events' in r || r.kind !== 'message' || !r.message.answers ? [] : [r.message.answers])));
  const before = (i: number) => slots.filter((c) => c.after === i).map((c) => c.node);
  return (
    // No presence around the rows: a sent row's key changes when the daemon numbers it, and a presence would draw both for a frame.
    <TypedAnswers.Provider value={typed}>
      {rows.map((r, i, all) => [
        ...before(i),
        ...(unread != null && !('events' in r) && r.kind === 'message' && r.id === unread ? [<UnreadLine key="unread" />] : []),
        'events' in r ? (
          <motion.div
            key={r.id}
            data-id={r.id}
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
      {before(-1)}
    </TypedAnswers.Provider>
  );
}

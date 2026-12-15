// A chat's rows, from its messages and transcript to what is drawn: the live stream and a found message's window draw the same lines.
import {
  asksAsSteps,
  chatView,
  holdTopRecord,
  drawsNothing,
  dropFirstSession,
  noMessageYet,
  keepRecordNames,
  onePerTask,
  placesOf,
  taskRuns,
  type ChatSource,
  type TaskEvent,
} from '@handline/app-core/chat';
import { foldBash, joinRuns, mergeRestarts, foldTurns } from '@handline/app-core/shared';
import { useAgentDetail, useNameOf, useProposals, useTasksById } from '@handline/app-data';
import type { Proposal } from '@handline/client';
import { useMe } from '@handline/app-react';
import { useEffect, useState, type ReactNode } from 'react';
import { motion } from 'framer-motion';
import { moveNoteAfter } from '#src/chat/agent/AccountSwitch.tsx';
import { ChatLine, type Reply } from '#src/chat/ChatLine.tsx';
import { RunAsk } from '#src/chat/RunAsk.tsx';
import { ChatTasks, TaskActivity } from '#src/chat/TaskActivity.tsx';
import { StepRows } from '#src/chat/StepRows.tsx';
import { insideOf } from '#src/chat/InsideLine.tsx';
import { TurnRecord } from '#src/chat/TurnRecord.tsx';
import { fade } from '#src/motion.ts';

const NO_EVENTS: TaskEvent[] = [];
const NO_RUNS: Proposal[] = [];

/** Where each agent's chat last drew its rows: the line a reader left (keptScroll) is there under the same name when they are back. */
const keptPlaces = new Map<string, ReturnType<typeof placesOf>>();

/** The lines of `agent`'s chat as it draws them: each task once, as a row where it first came up. `live`: the task changes heard since
 * the chat opened, which the live stream adds at its end. `keepPlaces`: the rows stand where they last stood when the chat opens again. */
export function useChatRows(source: ChatSource, agent: string, opts: { live?: TaskEvent[]; keepPlaces?: boolean } = {}) {
  const live = opts.live ?? NO_EVENTS;
  const nameOf = useNameOf();
  const me = useMe();
  // The lines the daemon lists for this chat, drawn by its own rules (mine): no tool lines; what the agent says to other agents shows as quiet lines.
  // A command it asked the person to run stays where it was asked, Run and Deny on it until answered, then how it ended.
  const proposals = useProposals().data?.proposals;
  const runs = (proposals ?? NO_RUNS).filter((p) => p.kind === 'run' && p.requested_by === agent);
  const view = chatView(source, agent, { asked: runs, steps: true });
  const { entries, bash } = foldBash(dropFirstSession(view.entries, { older: view.older }));
  const turns = foldTurns(asksAsSteps(entries, me));
  // What is drawn keeps its place as older pages land above it.
  const [places, setPlaces] = useState(() => (opts.keepPlaces ? keptPlaces.get(agent) : undefined));
  const tasked = onePerTask(taskRuns({ entries: turns, agent, me, nameOf, live }), places);
  const quiet = (r: (typeof tasked)[number]) => !('events' in r) && r.kind !== 'record' && drawsNothing(r);
  const inside = (r: (typeof tasked)[number]) =>
    !('events' in r) && r.kind === 'item' && !!r.item.session?.resumed && r.item.session.cause !== 'move';
  // A compaction stands as its own line, so it is never merged into a restart taken into a run of steps.
  const merge = (a: (typeof tasked)[number], b: (typeof tasked)[number]) => (inside(a) && !inside(b) ? null : mergeRestarts(a, b));
  const joined = keepRecordNames(joinRuns({ rows: tasked, quiet, inside, merge }), places);
  const isRecord = (r: (typeof joined)[number]) => !('events' in r) && r.kind === 'record';
  const hold = holdTopRecord(joined, {
    older: view.older,
    isRecord,
    bound: (r) => !quiet(r) && !inside(r) && !isRecord(r),
  });
  // Once the top record has shown, it stays: older pages land above it under the loading line, never taking drawn rows back.
  const [shownFor, setShownFor] = useState<string | null>(null);
  const shown = shownFor === agent;
  if (!hold.held && !shown && joined.some(isRecord)) setShownFor(agent);
  const held = hold.held && !shown;
  const rows = held ? hold.rows : joined;
  const now = placesOf(rows, places);
  if (now !== places) setPlaces(now);
  useEffect(() => {
    if (opts.keepPlaces) keptPlaces.set(agent, now);
  }, [agent, now, opts.keepPlaces]);
  // Every card's tasks read together, so the cards draw with their state at once; an older page reads only the tasks it brings.
  const taskIds = [...new Set(rows.flatMap((r) => ('events' in r ? r.events.map((e) => Number(e.id.slice(1))) : [])))].sort(
    (a, b) => a - b,
  );
  const tasks = useTasksById(taskIds);
  return {
    entries,
    /** What each ! line ran and printed, by its message. */
    bash,
    rows,
    /** Nothing said yet in this chat: it opens on its headline. */
    opening: !view.older && noMessageYet(entries),
    /** The top record is held back until the line above it is read: a skeleton stands in for it. */
    held,
    tasks: tasks.items,
    /** Every card's task is read, or its read failed. */
    cardsReady: tasks.ready,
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

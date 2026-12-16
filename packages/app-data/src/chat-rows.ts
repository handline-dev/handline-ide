// A chat's rows, from its messages and transcript to what a screen draws: the live stream and a found message's window give the same lines.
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
} from '@handline/app-core/chat';
import { foldBash, joinRuns, mergeRestarts, foldTurns } from '@handline/app-core/shared';
import type { Proposal, Task } from '@handline/client';
import { useMe } from '@handline/app-react';
import { useEffect, useState } from 'react';
import { useNameOf, useProposals } from '#src/read.ts';

const NO_RUNS: Proposal[] = [];

/** Where each agent's chat last drew its rows: the line a reader left (keptScroll) is there under the same name when they are back. */
const keptPlaces = new Map<string, ReturnType<typeof placesOf>>();

/** The lines of `agent`'s chat as it draws them: each task once, as a row where it first came up; `tasks` the rows of the tasks they
 * name. `keepPlaces`: the rows stand where they last stood when the chat opens again. */
export function useChatRows(source: ChatSource & { tasks: readonly Task[] }, agent: string, opts: { keepPlaces?: boolean } = {}) {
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
  const tasked = onePerTask(taskRuns({ entries: turns, agent, me, nameOf }), places);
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
  return {
    entries,
    /** What each ! line ran and printed, by its message. */
    bash,
    rows,
    /** Nothing said yet in this chat: it opens on its headline. */
    opening: !view.older && noMessageYet(entries),
    /** The top record is held back until the line above it is read: a skeleton stands in for it. */
    held,
    tasks: source.tasks,
    /** The words of each loaded message, for the line above a reply. */
    words: new Map(entries.flatMap((e) => (e.kind === 'message' ? [[e.message.id, e.message.body] as const] : []))),
    me,
  };
}

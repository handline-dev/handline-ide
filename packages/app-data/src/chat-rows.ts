// A chat's rows, from its messages and transcript to what a screen draws: the live stream and a found message's window give the same lines.
import { earlierTasks } from '#src/chat-fold.ts';
import { asksAsSteps, chatRows, chatView, dropFirstSession, noMessageYet, type ChatSource } from '@handline/app-core/chat';
import { foldBash } from '@handline/app-core/shared';
import type { Proposal, Task } from '@handline/client';
import { useMe } from '@handline/app-react';
import { useAgentDetail, useNameOf, useProposals, useTagOf } from '#src/read.ts';

/** Whether the fold of a temp's earlier tasks holds message `id`. */
export const foldHolds = ({ earlier, rows }: Pick<ReturnType<typeof useChatRows>, 'earlier' | 'rows'>, id: number | null) =>
  !!earlier && id !== null && rows.slice(0, earlier.from).some((r) => !('events' in r) && r.kind === 'message' && r.id === id);

const NO_RUNS: Proposal[] = [];

/** The lines of `agent`'s chat as it draws them, grouped only inside each part; `tasks` the rows of the tasks they name. */
export function useChatRows(source: ChatSource & { tasks: readonly Task[] }, agent: string) {
  const plain = useNameOf();
  const tagOf = useTagOf();
  // A temp's own chat names it as its tab does (town ③); anyone else, and the temp elsewhere, by plain name.
  const temp = tagOf(agent) !== plain(agent);
  const nameOf = (key: string) => (key === agent ? tagOf(key) : plain(key));
  const me = useMe();
  // The lines the daemon lists for this chat, drawn by its own rules (mine): no tool lines; what the agent says to other agents shows as quiet lines.
  // A command it asked the person to run stays where it was asked, Run and Deny on it until answered, then how it ended.
  const proposals = useProposals().data?.proposals;
  const runs = (proposals ?? NO_RUNS).filter((p) => p.kind === 'run' && p.requested_by === agent);
  // While the agent's cache has lapsed, a send starts a new conversation: its line shows above that message at once.
  const cacheExpired = useAgentDetail(agent).data?.cache_expired === true;
  const view = chatView(source, agent, { asked: runs, steps: true, cacheExpired, me });
  const { entries, bash } = foldBash(dropFirstSession(view.entries, { older: view.older }));
  const rows = chatRows({ entries: asksAsSteps(entries, me), agent, me, nameOf });
  return {
    entries,
    /** What each ! line ran and printed, by its message. */
    bash,
    rows,
    /** A temp's chat: where its last task starts and how many came before, which fold into one line. */
    earlier: temp ? earlierTasks(rows) : null,
    /** Nothing said yet in this chat: it opens on its headline. */
    opening: !view.older && noMessageYet(entries),
    tasks: source.tasks,
    me,
  };
}

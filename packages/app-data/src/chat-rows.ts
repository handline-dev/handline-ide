// A chat's rows, from its messages and transcript to what a screen draws: the live stream and a found message's window give the same lines.
import { asksAsSteps, chatRows, chatView, dropFirstSession, noMessageYet, type ChatSource } from '@handline/app-core/chat';
import { foldBash } from '@handline/app-core/shared';
import type { Proposal, Task } from '@handline/client';
import { useMe } from '@handline/app-react';
import { useNameOf, useProposals } from '#src/read.ts';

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

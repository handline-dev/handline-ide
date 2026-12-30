// Who a comment on a task reaches, as the daemon will tell it.
import { ownerOf, refsIn, toRefs } from '@handline/app-core/shared';
import type { TaskDetail } from '@handline/client';
import { useServes } from '#src/data-context.ts';
import { useAgents, useDirectory, useRead } from '#src/read.ts';

/** The agents `text` reaches, or `to` when the comment hands the task on: the daemon's own answer (task.comment.recipients) where it is
 *  served, else the agents the words name, else the holder. A seat reads as its agent. */
export function useCommentReach(t: Pick<TaskDetail, 'id' | 'to'>, text: string, to: string | null): string[] {
  const dir = useDirectory();
  const known = useAgents().data?.agents.map((a) => a.key) ?? [];
  const named = [...new Set(refsIn(toRefs(dir, text)).filter((n) => known.includes(n)))];
  const served = useServes('task.comment.recipients').served;
  // Asked again only when the @names change.
  const asked = named.map((key) => `<@${key}>`).join(' ');
  const params = { task: t.id, text: asked };
  const told = useRead('task.comment.recipients', params, { enabled: served && !to, keepRows: true }).data?.recipients;
  const own = named.length ? named : [to ?? t.to];
  const reached = !to && told ? told.map((r) => r.agent) : own;
  return [...new Set(reached.map((key) => ownerOf(dir, key)))];
}

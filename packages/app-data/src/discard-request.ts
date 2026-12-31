// What a Discard of requests asks first when open work serves them: the words both apps show, and the work itself, read at the press.
import { useCallback } from 'react';
import { isPersonKey } from '@handline/app-core/shared';
import { useStore } from '@handline/app-react';
import type { Task } from '@handline/client';
import { useNameOf } from '#src/read.ts';
import { useRequests } from '#src/requests.ts';

export interface DiscardQuestion {
  title: string;
  /** Who works on that work now; empty when nobody does. */
  line: string;
}

/** `open`: how many open tasks go with the requests; `working`: the agent's name of each one worked on now. Null with no open task:
 * the requests are discarded at once. */
export function discardQuestion({
  requests,
  open,
  working,
}: {
  requests: number;
  open: number;
  working: readonly string[];
}): DiscardQuestion | null {
  if (!open) return null;
  const [these, their] = requests === 1 ? ['this request', 'its'] : [`${requests} requests`, 'their'];
  return { title: `Discard ${these} and ${their} ${open === 1 ? 'open task' : `${open} open tasks`}?`, line: workingLine(working) };
}

function workingLine(working: readonly string[]): string {
  const agents = [...new Set(working)];
  if (!agents.length) return '';
  if (agents.length > 2) return `${agents.length} agents are working on them now`; // copy-ok: the agreed words
  const tasks = working.length === 1 ? 'one' : working.length;
  return `${agents.join(' and ')} ${agents.length === 1 ? 'is' : 'are'} working on ${tasks} now`;
}

/** The question to ask before `requests` are discarded, null when no open work serves them. A discard the person confirmed there sends
 * `confirm_request_work`; one that was not asked goes without it, so the daemon refuses it when work was opened meanwhile. */
export function useDiscardQuestion(): (requests: readonly number[]) => Promise<DiscardQuestion | null> {
  const { client } = useStore();
  const { inProgress } = useRequests();
  const nameOf = useNameOf();
  return useCallback(
    async (requests) => {
      // These two states are read whole; a list of every state comes in pages.
      const lists = await Promise.all(
        requests.flatMap((request) => (['open', 'draft'] as const).map((state) => client.call('tasks.list', { request, state }))),
      );
      // The list also holds what stands below such a task for another request, and that stays.
      const open = new Map(
        lists.flatMap(({ items }) => items.filter((t) => t.request !== t.id && requests.includes(t.request ?? 0)).map((t) => [t.id, t])),
      );
      const atWork = (t: Task) => {
        const progress = inProgress.find((r) => r.task === t.request);
        // Another person's request is not in this person's list: its task's own state says it.
        return progress ? progress.running.some((w) => w.task === t.id) : t.state === 'doing' && !t.waiting && !isPersonKey(t.acting);
      };
      const working = [...open.values()]
        .filter(atWork)
        .sort((a, b) => a.id - b.id)
        .map((t) => nameOf(t.acting ?? t.to));
      return discardQuestion({ requests: requests.length, open: open.size, working });
    },
    [client, inProgress, nameOf],
  );
}

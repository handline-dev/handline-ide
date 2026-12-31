// Taking tasks over from an offline machine: the machines they can go to, the words both apps say, and the move of each, told apart when only some go.
import { useState } from 'react';
import { useQueries } from '@tanstack/react-query';
import { count } from '@handline/app-core/shared';
import { choicesOf, pickable } from '@handline/app-core/tasks';
import { useMe, useStore } from '@handline/app-react';
import type { RequestsViewRow } from '@handline/client';
import { useData, useServes } from '#src/data-context.ts';
import { why } from '#src/errors.ts';
import { SNAPSHOT_STALE_MS, useRead } from '#src/read.ts';
import { keyOf } from '#src/reads.ts';
import { useWrite } from '#src/write.ts';

/** Tasks that wait on one offline machine, as task.move names them. */
export type Waits = NonNullable<RequestsViewRow['offline_device']>['tasks'];

/** "2 tasks wait". */
export const tasksWait = (n: number): string => `${count(n, 'task')} ${n === 1 ? 'waits' : 'wait'}`;

/** What taking work over from `device` can cost. */
export const startsOver = (device: string): string =>
  // eslint-disable-next-line handline/copy -- the agreed words
  `Uncommitted work on ${device} may be lost.`;

/** Why tasks did not move, `whys` one for each that did not: the reason, after how many when others moved. */
function notMoved(whys: readonly string[], asked: number): string {
  const why = [...new Set(whys.filter(Boolean))].join(' ');
  if (why && whys.length === asked) return why;
  return [`${count(whys.length, 'task')} did not move`, why].filter(Boolean).join(': ');
}

/** The machines all of `tasks` can go to; undefined until every one's places are read. */
export function useTakeOverChoices(tasks: Waits) {
  const store = useStore();
  const me = useMe();
  const { daemon } = useData();
  const { served, open } = useServes('task.places');
  const nodesRead = useRead('node.status', {});
  const nodes = nodesRead.data?.nodes;
  const reads = useQueries({
    queries: tasks.map(({ task }) => ({
      queryKey: keyOf(daemon, 'task.places', { task }),
      queryFn: () => store.client.call('task.places', { task }),
      enabled: served && open,
      staleTime: SNAPSHOT_STALE_MS,
    })),
  });
  const asks = reads.flatMap(({ data }) => (data ? [data] : []));
  const from = tasks[0]?.from ?? '';
  const groups = nodes && asks.length === tasks.length ? choicesOf({ at: from, asks, nodes, me, leaving: true }) : undefined;
  const choices = groups && [...groups.shared, ...groups.own];
  return {
    device: nodes?.find((n) => n.id === from)?.name ?? 'Device',
    choices,
    failed: !choices && (nodesRead.isError || reads.some((r) => r.isError)),
    retry: () => {
      if (nodesRead.isError) void nodesRead.refetch();
      reads.forEach((r) => r.isError && void r.refetch());
    },
  };
}

/** Moves the tasks one after another: those refused, and why in one sentence, empty when every one was accepted. */
export async function moveEach(tasks: Waits, move: (t: Waits[number]) => Promise<unknown>): Promise<{ stay: Waits; said: string }> {
  const stay: Waits = [];
  const whys: string[] = [];
  for (const t of tasks) {
    try {
      await move(t);
    } catch (e) {
      stay.push(t);
      whys.push(why(e));
    }
  }
  return { stay, said: stay.length ? notMoved(whys, tasks.length) : '' };
}

/** The pick of a machine and the move of `asked` to it. */
export function useTakeOver(asked: Waits) {
  // The tasks still to move: those refused stay, to be tried again.
  const [left, setLeft] = useState(asked);
  const [picked, setPicked] = useState<string>();
  const [refusal, setRefusal] = useState('');
  const [busy, setBusy] = useState(false);
  const { mutateAsync: move } = useWrite('task.move', undefined, { inline: true });
  const at = useTakeOverChoices(left);
  // A pick that is offered no more leaves none: another one is the person's to pick.
  const open = pickable(at.choices ?? []);
  const to = picked === undefined ? open[0]?.to : open.find((c) => c.to === picked)?.to;
  /** Moves them; the refusal, empty when every one was accepted. */
  const go = async (): Promise<string> => {
    if (!to || busy) return refusal;
    setPicked(to);
    setBusy(true);
    setRefusal('');
    const { stay, said } = await moveEach(left, (t) => move({ ...t, to }));
    if (stay.length) setLeft(stay);
    setRefusal(said);
    setBusy(false);
    return said;
  };
  const pick = (next: string) => {
    if (busy) return;
    setPicked(next);
    // The refusal is of the machine picked before.
    if (next !== to) setRefusal('');
  };
  return { ...at, count: left.length, picked: to, pick, busy, refusal, go };
}

// Where a task runs and where the reader may move it, for its screen and its agent's chat.
import { taskPlaceOf } from '@handline/app-core/tasks';
import { useMe, useStore } from '@handline/app-react';
import { useQueries } from '@tanstack/react-query';
import type { AgentView, TaskDetail } from '@handline/client';
import { useData } from '#src/data-context.ts';
import { toolName } from '#src/login-need.ts';
import { keyOf } from '#src/reads.ts';
import { useAgents, useRead, useTask } from '#src/read.ts';
import { usePending, useWrite } from '#src/write.ts';

type TaskPlace = NonNullable<ReturnType<typeof taskPlaceOf>>;

export type RunOn = TaskPlace['choices'] & {
  /** Moves the task to a choice; the one it is on already is left as it is. */
  move: (to: string) => void;
  /** A move is on its way or runs. */
  moving: boolean;
  /** Reads the choices again: sharing, node state and logins change without the tasks feed saying so. */
  refresh: () => void;
};

/** Whether where work runs says anything: a second machine or a second person is in the team. */
export function useManyPlaces(): boolean {
  const nodes = useRead('node.status', {}).data?.nodes.length ?? 0;
  const people = useRead('people.list', {}).data?.people.filter((p) => !p.removed).length ?? 0;
  return nodes > 1 || people > 1;
}

/** The tool an agent runs: its kind names one in front of the model and effort, unless it is claude. */
export const vendorOf = (a: AgentView | undefined): string => {
  const words = a?.kind?.split(' ') ?? [];
  return words.length > 2 ? words[0] : 'claude';
};

const ENDED = new Set(['done', 'discarded']);

/** Where `task` runs and its Run on menu; null where that says nothing, before it has a machine and once it has ended. */
export function useTaskPlace(task: TaskDetail | undefined): { place: TaskPlace; runOn: RunOn } | null {
  const me = useMe();
  const many = useManyPlaces();
  const nodes = useRead('node.status', {}).data?.nodes;
  const holder = task?.acting ?? task?.to;
  const agent = useAgents().data?.agents.find((a) => a.key === holder);
  const on = many && !!task?.device && !ENDED.has(task.state);
  // Which machine is the least busy, what each shares and who is logged in there move with no event of the task's.
  const placesRead = useRead('task.places', { task: task?.id ?? 0 }, { enabled: on, refetchMs: 10_000 });
  const places = placesRead.data;
  const write = useWrite('task.move', String(task?.id ?? 0));
  // The sheet that sends the move closes at the press, so what opened it finds the move among the writes that are out.
  const sent = usePending('task.move').some((p) => p.task === task?.id);
  if (!on || !task || !nodes) return null;
  const place = taskPlaceOf({ task, nodes, places, need: agent?.needs_login, me, tool: toolName(vendorOf(agent)) });
  if (!place) return null;
  const moving = sent || place.state?.kind === 'moving';
  const move = (to: string) => {
    const target = to === 'shared' ? places?.shared : to;
    if (!moving && target && target !== place.node) write.mutate({ task: task.id, from: place.node, to });
  };
  return { place, runOn: { ...place.choices, move, moving, refresh: () => void placesRead.refetch() } };
}

/** The same for the task `agent` works on now, and the machine its login is missing on with how many other agents wait for that login. */
export function useAgentPlace(agent: string) {
  const many = useManyPlaces();
  const agents = useAgents().data?.agents;
  const nodes = useRead('node.status', {}).data?.nodes;
  const a = agents?.find((x) => x.key === agent);
  const id = a?.task?.id;
  const task = useTask(id ?? 0, { enabled: many && id !== undefined }).data;
  const at = useTaskPlace(task);
  const need = a?.needs_login;
  const waits = (x: typeof a) => !!need && x?.needs_login?.machine === need.machine && x.needs_login.vendor === need.vendor;
  const device = need && nodes?.find((n) => n.id === need.machine)?.name;
  const others = agents?.filter((x) => x.key !== agent && waits(x)).length ?? 0;
  return { at, task: id, loginOn: many && device ? { device, others } : null };
}

/** The tasks of the agents' current work whose move to another machine runs now, each with the machine it goes to and its stage. */
export function useMovingTasks(): { task: number; to: string; stage: string }[] {
  const store = useStore();
  const { daemon } = useData();
  const many = useManyPlaces();
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const ids = useAgents().data?.agents.flatMap((a) => (a.task ? [a.task.id] : [])) ?? [];
  return useQueries({
    queries: ids.map((task) => ({
      queryKey: keyOf(daemon, 'task.get', { task }),
      queryFn: () => store.client.call('task.get', { task }),
      enabled: many,
      staleTime: Infinity,
    })),
    combine: (results) =>
      results.flatMap((r) => {
        const last = r.data?.last_action;
        if (last?.kind !== 'task_move' || last.state !== 'running') return [];
        return [{ task: r.data!.id, to: nodes.find((n) => n.id === last.target)?.name ?? 'another device', stage: last.stage }];
      }),
  });
}

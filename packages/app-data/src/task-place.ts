// Where a task runs and where the reader may move it, for its screen and its agent's chat.
import type { BarContext } from '@handline/app-core/agents';
import {
  choicesOf,
  heldBy,
  moveStepsOf,
  noRoomOf,
  sendOfTask,
  startChoicesOf,
  startFoot,
  startWords,
  taskPlaceOf,
} from '@handline/app-core/tasks';
import { useMe, useStore } from '@handline/app-react';
import { useQueries } from '@tanstack/react-query';
import { useState } from 'react';
import type { AgentView, Node, TaskDetail } from '@handline/client';
import { useData } from '#src/data-context.ts';
import { useHoldNames } from '#src/hold-names.ts';
import { toolName, useTaskDevice } from '#src/login-need.ts';
import { keyOf } from '#src/reads.ts';
import { useAgents, useDirectory, useRead, useTask, useTasks } from '#src/read.ts';
import { usePending, useWrite } from '#src/write.ts';

export { moveConfirmOf, pickable } from '@handline/app-core/tasks';

type TaskPlace = NonNullable<ReturnType<typeof taskPlaceOf>>;

export type RunOn = TaskPlace['choices'] & {
  /** Moves the task to a choice; the one it is on already is left as it is. */
  move: (to: string) => void;
  /** The same, stopping a turn in progress instead of waiting for its end. */
  moveNow: (to: string) => void;
  /** Whether that choice moves the work, or is only kept. */
  moves: (to: string) => boolean;
  /** A move is on its way or runs. */
  moving: boolean;
  /** What becomes of the uncommitted edits where the work runs now, for the note under the menu. */
  edits: string;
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

/** Whether picking `to` moves the work off `at`. Automatic moves only work `stranded` on a device that is offline or gone. */
const pickMoves = (to: string, at: string, stranded: boolean): boolean => to !== at && (to !== 'automatic' || stranded);

/** A move takes edits along only from work that started, on a device that is reached; the task's note then says which came. */
const editsNote = (device: string, stay: boolean): string =>
  stay
    ? // eslint-disable-next-line handline/copy -- the agreed words
      `Edits not committed stay on ${device}.`
    : // eslint-disable-next-line handline/copy -- the agreed words
      `Edits not committed come along when possible. The rest stay on ${device}.`;

const ENDED = new Set(['done', 'discarded']);

/** `task` as it will read once the daemon answers a send of it: from the press, a waiting task is on its way to the device picked. */
export function useSentTask<T extends TaskDetail | undefined>(task: T): T {
  const pending = usePending('task.move').find((p) => p.task === task?.id);
  // The word for "whichever device", as the sends name it.
  const any = pending?.to === 'automatic' || pending?.to === 'shared';
  const places = useRead('task.places', { task: task?.id ?? 0 }, { enabled: !!task && any }).data;
  if (!task || !pending || task.state !== 'queued') return task;
  const picked = pending.to === 'automatic' ? places?.automatic : places?.shared;
  const target = (any ? picked : pending.to) ?? pending.to;
  return { ...task, last_action: { id: 0, kind: 'task_move', state: 'running', stage: 'wait', target, said: '' } };
}

const stagesSeen = new Map<string, string[]>();

/** The steps of the move `action` at `stage`. The action carries only its present stage, so a past step is listed only when this app saw
 * it: a page opened late shows fewer steps, never a check on one that did not happen. */
export function useMoveSteps(o: { action: number; stage: string; to: string }): ReturnType<typeof moveStepsOf> {
  const { daemon } = useData();
  // Action ids are one daemon's own.
  const move = `${daemon}:${o.action}`;
  const seen = stagesSeen.get(move) ?? [];
  if (!seen.includes(o.stage)) stagesSeen.set(move, [...seen, o.stage]);
  return moveStepsOf({ ...o, seen: stagesSeen.get(move) ?? [] });
}

/** Where `task` runs and its Run on menu; null where that says nothing, before it has a machine and once it has ended. */
export function useTaskPlace(read: TaskDetail | undefined): { place: TaskPlace; runOn: RunOn } | null {
  const task = useSentTask(read);
  const me = useMe();
  const many = useManyPlaces();
  const nodes = useRead('node.status', {}).data?.nodes;
  const holder = task?.acting ?? task?.to;
  const agent = useAgents().data?.agents.find((a) => a.key === holder);
  const sentWaiting = task?.state === 'queued' && task.last_action?.kind === 'task_move';
  // A send is told with one device too.
  const on = !!task && (many ? !!task.device || sentWaiting : !!sendOfTask(task)) && !ENDED.has(task.state);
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
  const lost = place.held?.kind === 'offline';
  const moves = (to: string) => pickMoves(to, place.node, lost);
  const send = (to: string, { now }: { now: boolean }) => {
    const choice = [...place.choices.shared, ...place.choices.own].find((c) => c.to === to);
    if (!moving && choice && (!choice.current || moves(to)))
      write.mutate({ task: task.id, from: task.device ?? '', to, ...(now && { now }) });
  };
  const move = (to: string) => send(to, { now: false });
  const moveNow = (to: string) => send(to, { now: true });
  const edits = editsNote(place.device, task.state === 'queued' || lost);
  return { place, runOn: { ...place.choices, move, moveNow, moves, moving, edits, refresh: () => void placesRead.refetch() } };
}

/** The device `agent` runs on and the menu that picks it, with a task or without; null with one device. */
export function useAgentDevicePick(agent: string) {
  const me = useMe();
  const nodes = useRead('node.status', {}).data?.nodes;
  const on = (nodes?.length ?? 0) > 1;
  // Logins, sharing and load move what can take it with no event of the agent's.
  // A move under way is read often, so its end shows as it happens.
  const [running, setRunning] = useState(false);
  const read = useRead('agent.places', { agent }, { enabled: on, refetchMs: running ? 1_000 : 10_000 });
  if (running !== (read.data?.last_action?.state === 'running')) setRunning(!running);
  const write = useWrite('agent.device.move', agent);
  const sent = usePending('agent.device.move').find((p) => p.agent === agent);
  const held = useAgentPlace(agent).at?.place.held;
  // Helpers too, which useAgents leaves out.
  const begun = !!useRead('agents.list', {}).data?.agents.find((a) => a.key === agent)?.task;
  const places = read.data;
  if (!on || !nodes || !places) return null;
  const current = places.current ?? '';
  const lost = current !== '' && !nodes.find((n) => n.id === current)?.online;
  // With no work there, Automatic has nothing to move: the next task is placed when it starts.
  const stranded = lost && (begun || places.edits_may_stay);
  const nameOf = (id: string | undefined) => nodes.find((n) => n.id === id)?.name ?? 'another device';
  // A press that moves nothing shows its check at once; one that moves says so until the daemon answers.
  const moves = (to: string) => pickMoves(to, current, stranded);
  const stays = !!sent && !moves(sent.to);
  const chosen = stays ? sent.to !== 'automatic' : places.chosen;
  const last = places.last_action;
  let deviceMove: BarContext['deviceMove'] = null;
  if (sent && !stays)
    deviceMove = { kind: 'moving', to: nameOf(sent.to === 'automatic' ? (places.automatic ?? '') : sent.to), stage: 'wait' };
  else if (last?.state === 'running') deviceMove = { kind: 'moving', to: nameOf(last.target), stage: last.stage };
  else if (last?.state === 'failed')
    deviceMove = {
      kind: 'failed',
      to: nameOf(last.target),
      why: last.said.trim(),
      action: last.id,
      endedAt: last.ended_at ?? null,
      canMove: places.can_move,
    };
  const choices = choicesOf({ at: current, asks: [{ ...places, chosen }], nodes, me });
  const moving = !!sent || last?.state === 'running';
  const send = (to: string) => write.mutate({ agent, from: current, to });
  // Under Automatic the chip names what the menu says: work not started yet would take that device, not the one it was last on.
  // Started work whose device is offline is still there, and Take over is what moves it.
  const stuck = held?.kind === 'offline' || stranded;
  const runs = chosen || stuck ? current : (places.automatic ?? current);
  return {
    name: runs ? nameOf(runs) : null,
    /** The id of the device `name` says, '' where none is known. */
    node: runs,
    /** The device its session is on, or was last on. */
    device: current ? nameOf(current) : null,
    chosen,
    canMove: places.can_move && !moving,
    editsMayStay: places.edits_may_stay,
    /** What becomes of the uncommitted edits, for the note under the menu; null where none stay. */
    edits: places.edits_may_stay && current ? editsNote(nameOf(current), lost) : null,
    /** The device is offline or gone. */
    lost,
    moving,
    moves,
    choices,
    deviceMove,
    move: (to: string) => {
      const choice = [...choices.shared, ...choices.own].find((c) => c.to === to);
      if (!moving && choice && (!choice.current || moves(to))) send(to);
    },
    /** The failed move again; one Automatic made off a lost device leaves no device picked. */
    retry: () => {
      if (!moving && last?.target) send(lost && !places.chosen ? 'automatic' : last.target);
    },
    retrying: !!sent,
    refresh: () => void read.refetch(),
  };
}

/** The device `agent` is on: the one its pick names, else its task's, else its workspace's; undefined until it is read. */
export function useAgentDevice(agent: string): Node | undefined {
  const row = useAgents().data?.agents.find((a) => a.key === agent);
  const workspaces = useRead('workspaces.list', {}).data?.workspaces;
  const nodes = useRead('node.status', {}).data?.nodes;
  const task = useTaskDevice(agent);
  const picked = useAgentDevicePick(agent)?.node;
  // With one device there is no pick to read; a read that failed leaves the task's and workspace's rule.
  const picks = (nodes?.length ?? 0) > 1;
  const reading = useRead('agent.places', { agent }, { enabled: picks }).isLoading;
  if (reading) return undefined;
  if (picked) return nodes?.find((n) => n.id === picked);
  if (!row || !workspaces || task === undefined) return undefined;
  const machine = task ?? workspaces.find((w) => w.key === row.workspace)?.machine;
  return nodes?.find((n) => (machine ? n.id === machine : n.self));
}

/** The same for the task `agent` works on now, or the first no device starts, and the machine its login is missing on with how many other agents wait for that login. */
export function useAgentPlace(agent: string) {
  const many = useManyPlaces();
  const agents = useAgents().data?.agents;
  const nodes = useRead('node.status', {}).data?.nodes;
  const a = agents?.find((x) => x.key === agent);
  // One no device starts is not worked on, so the agent's row has none: the status names it.
  const unstarted = a?.status?.reason.startsWith('devices_') ? a.status.tasks?.[0] : undefined;
  const id = a?.task?.id ?? unstarted;
  const task = useTask(id ?? 0, { enabled: id !== undefined && (many || unstarted !== undefined) }).data;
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

/** Start now for a task that waits to start; null where it is not offered. */
export function useStartNow(task: TaskDetail | undefined) {
  const me = useMe();
  const nodes = useRead('node.status', {}).data?.nodes;
  // Helpers too, which useAgents leaves out.
  const agents = useRead('agents.list', {}).data?.agents;
  const holder = task?.acting ?? task?.to;
  const agent = agents?.find((a) => a.key === holder);
  const waits = task?.state === 'queued' && !task.blockers.length;
  const read = useRead('task.places', { task: task?.id ?? 0 }, { enabled: waits, refetchMs: 10_000 });
  const write = useWrite('task.move', String(task?.id ?? 0));
  const sent = usePending('task.move').some((p) => p.task === task?.id);
  const menu = nodes ? startChoicesOf({ places: read.data, nodes, me }) : null;
  const underWay = sent || task?.last_action?.state === 'running';
  const offered = !!menu && waits && !underWay;
  if (!task || !nodes || !offered) return null;
  const helperOwn = !!agent?.hired_from && agent.task?.id === task.id;
  // A task no device starts is the agent's own to start: it goes to the picked device itself, with no helper.
  const agentOwn = !!agent?.status?.reason.startsWith('devices_') && agent.status.tasks?.[0] === task.id;
  const ran = nodes.find((n) => n.id === task.device)?.name ?? null;
  return {
    helperOwn,
    ...menu,
    foot: startFoot({ agent: agent?.name ?? '', own: helperOwn || agentOwn, ran }),
    start: (to: string) => write.mutate({ task: task.id, from: task.device ?? '', to }),
    refresh: () => void read.refetch(),
  };
}

export type StartNow = NonNullable<ReturnType<typeof useStartNow>>;

/** A send of a waiting task, as a chat tells it: under way, or failed there. */
export function useSend(task: TaskDetail | undefined): { failed: boolean; device: string; why: string } | null {
  const nodes = useRead('node.status', {}).data?.nodes;
  const send = task ? sendOfTask(task) : null;
  if (!send) return null;
  const device = nodes?.find((n) => n.id === send.target)?.name ?? 'another device';
  return { failed: send.state === 'failed', device, why: send.said };
}

export type NoRoom = { task: TaskDetail; send: ReturnType<typeof useSend> };

/** The task of `agent`'s that waits for room for a helper, shown under the one it works on, sent from the press on. */
export function useNoRoom(agent: string): NoRoom | undefined {
  const current = useAgents().data?.agents.find((a) => a.key === agent)?.task?.id;
  const queued = useTasks({ acting: agent, state: 'queued' }, { enabled: current !== undefined }).data?.items;
  const first = noRoomOf(queued ?? [], current);
  const task = useSentTask(useTask(first?.id ?? 0, { enabled: !!first }).data);
  const send = useSend(task);
  return task && { task, send };
}

type By = ReturnType<typeof heldBy>;

/** What to say in place of a failed start: its account's limit or its offline device fails another start the same way. */
export const failsAgain = (by: By): By => (by?.kind === 'limit' || by?.kind === 'offline' ? by : null);

/** The start of the task a helper holds and has not started, for its chat's bar; `task` is what Start now sends. */
export function useHelperStart(helper: AgentView | undefined): { start: BarContext['helperStart']; task: TaskDetail | undefined } {
  const dir = useDirectory();
  const names = useHoldNames();
  const task = useTask(helper?.task?.id ?? 0, { enabled: !!helper?.task }).data;
  const offer = useStartNow(helper ? task : undefined);
  const sentTask = useSentTask(task);
  const send = useSend(sentTask);
  if (!helper) return { start: null, task };
  const by = heldBy(task?.waiting?.cause, names);
  if (!send) return { start: offer?.helperOwn ? { kind: 'waiting', why: startWords(dir, offer.reason), by } : null, task };
  const { failed, device } = send;
  if (!failed) return { start: { kind: 'sent', device }, task };
  const why = startWords(dir, send.why);
  const cause = failsAgain(by);
  return { start: cause ? { kind: 'waiting', why, by: cause } : { kind: 'failed', device, why }, task };
}

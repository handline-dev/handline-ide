// The Requests row of a machine offline for an hour, as the daemon makes it: the tasks waiting there that the person may move now.
import { seatPorts, type MoveCall } from '#src/taskmove.ts';
import type { ModuleHost } from '#src/modules.ts';
import type { Pending } from '#src/taskcomments.ts';
import { taskPlaces } from '#src/taskplaces.ts';

const HOUR_MS = 3_600_000;

export function offlineRequests(d: ModuleHost, person: string): Pending[] {
  const { admin, sessions, tasks } = d;
  const now = d.iso();
  const callerNode = () => ''; // task.places never asks where the caller is
  const call: Omit<MoveCall, 'p'> = {
    tasks,
    admin,
    sessions,
    accounts: d.accounts,
    caller: { key: person, kind: 'person' },
    callerNode,
    now,
    ...seatPorts(d),
  };
  return admin.lentNodes(now).flatMap((row) => {
    const { id: node, name, last_seen: since } = row as { id: string; name: string; last_seen: string | null };
    const age = since ? Date.parse(now) - Date.parse(since) : 0;
    if (!since || age < HOUR_MS || !admin.moveSide(node)?.offline) return [];
    const movable = tasks.all().filter((t) => {
      if (tasks.deviceOn(t) !== node || t.state === 'done' || t.state === 'discarded') return false;
      const { can_move, places } = taskPlaces({ ...call, p: { task: t.id } });
      return can_move && places.some((p) => p.node !== node && p.unavailable_reason == null);
    });
    if (!movable.length) return [];
    return [
      {
        task: null,
        title: `${name} is offline`,
        kind: 'decide' as const,
        source: 'offline_device' as const,
        id: `${node}@${Math.floor(Date.parse(since) / 1000)}`,
        agent: null,
        ask: null,
        warning: null,
        items: [],
        unread: 0,
        first_unread: null,
        last_at: new Date(Date.parse(since) + HOUR_MS).toISOString(),
        offline_device: { node, since, tasks: movable.map((t) => ({ task: t.id, from: node })) },
      },
    ];
  });
}

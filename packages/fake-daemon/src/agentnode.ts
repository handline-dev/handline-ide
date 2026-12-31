// The machine an agent is on, in the live daemon's order: its open session's, else its open task's device, its workspace's machine
// or its last session's. An agent that never ran has none.
import type { Session } from '#src/session.ts';
import type { Row } from '#src/taskrow.ts';
import { SELF_NODE } from '#src/usage.ts';

export interface Places {
  readonly tasks: { deviceOf(id: number | undefined): string | undefined };
  readonly spaces: { pinnedMachine(key: string): string | undefined };
}

/** Where a session that opens now runs. */
export const startNode = (s: Session, { tasks, spaces }: Places): string =>
  tasks.deviceOf(s.fx.task?.id) ?? spaces.pinnedMachine(s.fx.name) ?? s.node ?? SELF_NODE;

/** Where a task is: its kept device, else the machine of the open session that works on it. */
export function taskDevice(t: Row, sessions: Map<string, Session>, places: Places): string | null {
  if (t.device) return t.device;
  const s = sessions.get(t.acting ?? t.to);
  if (t.state === 'done' || t.state === 'discarded' || !s?.open || s.fx.task?.id !== t.id) return null;
  return agentNode(s, places);
}

export function agentNode(s: Session, places: Places): string | null {
  if (!s.open && s.sessionId === null && s.node === undefined) return null;
  // A seeded open session has none yet: the first read records it, so it stays there.
  return s.open ? (s.node ??= startNode(s, places)) : startNode(s, places);
}

// An agent whose workspace is on a lent machine: AgentView.held_on.
import type { AgentView, Timestamp } from '@handline/contract';
import type { FakeAdmin } from '#src/admin.ts';
import type { Session } from '#src/session.ts';
import type { FakeTasks } from '#src/tasks.ts';
import { unsharedOf } from '#src/unshared.ts';

interface Host {
  readonly sessions: Map<string, Session>;
  readonly admin: FakeAdmin;
  readonly tasks: FakeTasks;
  readonly spaces: { machineOf(agent: string): string };
  iso(): Timestamp;
}

/** The lent machine the agent's workspace is on, silent while it is offline or not linked; null on the master's own. */
function heldOn(d: Host, agent: string): AgentView['held_on'] {
  const at = d.iso();
  const node = d.admin.lentNodes(at).find((n) => n.id === d.spaces.machineOf(agent));
  if (!node) return null;
  const silent = node.online === false || d.admin.device(String(node.device)).connected === false;
  const since = silent ? Math.floor(Date.parse(String(node.last_seen)) / 1000) : null;
  const unshared = unsharedOf(d)
    .on(String(node.id))
    .some((u) => u.agent === agent);
  return { node: String(node.id), machine: String(node.name), silent_since: since, unshared };
}

/** Sets held_on on every agent whose workspace a seed placed on a lent machine, and takes it off one whose session was taken back; the
 * agents it changed for. */
export function holdPlaced(d: Host): Session[] {
  const changed: Session[] = [];
  for (const s of d.sessions.values()) {
    const held = unsharedOf(d).wasTaken(s.fx.name) ? null : heldOn(d, s.fx.name);
    const was = s.fx.view?.held_on ?? null;
    if ((held || was) && JSON.stringify(held) !== JSON.stringify(was)) {
      s.fx.view = { ...s.fx.view, held_on: held };
      changed.push(s);
    }
  }
  return changed;
}

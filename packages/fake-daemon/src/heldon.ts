// An agent whose workspace is on a lent machine: AgentView.held_on.
import type { AgentView, Timestamp } from '@handline/contract';
import type { FakeAdmin } from '#src/admin.ts';
import type { Session } from '#src/session.ts';

interface Host {
  readonly sessions: Map<string, Session>;
  readonly admin: FakeAdmin;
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
  return { node: String(node.id), machine: String(node.name), silent_since: since };
}

/** Sets held_on on every agent whose workspace a seed placed on a lent machine. */
export function holdPlaced(d: Host): void {
  for (const s of d.sessions.values()) {
    const held = heldOn(d, s.fx.name);
    if (held) s.fx.view = { ...s.fx.view, held_on: held };
  }
}

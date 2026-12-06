// An agent whose workspace is on a lent machine: AgentView.held_on, and agent.restart_here while that machine is silent.
import type { AgentView, Timestamp } from '@handline/contract';
import type { FakeAdmin } from '#src/admin.ts';
import { refused } from '#src/errors.ts';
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
  return { node: String(node.id), machine: String(node.name), silent_since: since, restart_here: silent };
}

/** Sets held_on on every agent whose workspace a seed placed on a lent machine. */
export function holdPlaced(d: Host): void {
  for (const s of d.sessions.values()) {
    const held = heldOn(d, s.fx.name);
    if (held) s.fx.view = { ...s.fx.view, held_on: held };
  }
}

/** agent.restart_here as the daemon answers it: refused unless that machine is silent; else its session there is dropped, and it starts
 * when its workspace's machine is back. */
export function restartHere({ s, ok }: { s: Session; ok: (said: string) => object }): object {
  const held = s.fx.view?.held_on;
  if (!held) throw refused({ gate: 'state', reason: 'its session is not on another machine' });
  if (!held.restart_here) throw refused({ gate: 'state', reason: `${held.machine} is online and linked: it runs there` });
  s.fx.view = { ...s.fx.view, held_on: null };
  return ok(`it waits for ${held.machine}`);
}

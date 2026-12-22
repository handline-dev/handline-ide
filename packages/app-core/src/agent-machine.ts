import type { AgentView } from '@handline/client';

type Node = { id: string; name: string; self?: boolean };

const short = (name: string) => name.split('.')[0] || name;

/** The agent's machine: the one its session is held on, else the master's own; null before the agents and the master are read. */
export function machineOf(agent: string, agents: readonly Pick<AgentView, 'key' | 'held_on'>[] | undefined, nodes: readonly Node[]) {
  const master = nodes.find((n) => n.self);
  if (!master || !agents) return null;
  const held = agents.find((a) => a.key === agent)?.held_on;
  return held
    ? { node: held.node, name: short(held.machine), master: short(master.name), offline: held.silent_since !== null }
    : { node: master.id, name: short(master.name), master: short(master.name), offline: false };
}

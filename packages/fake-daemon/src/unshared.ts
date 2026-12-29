// Sessions left on a machine whose Share no longer allows the person they run for, and their take-back (node.sessions.stop): the daemon's
// node.status unshared_sessions and AgentView.held_on.unshared. Every fake agent runs for the owner, and a session is where its workspace is.
import type { Timestamp } from '@handline/contract';
import type { Conn } from '#src/conn.ts';
import { invalidParams, refused } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';
import type { FakeAdmin } from '#src/admin.ts';
import type { Share } from '#src/share.ts';
import type { Session } from '#src/session.ts';
import type { FakeTasks } from '#src/tasks.ts';

/** One node.status unshared_sessions row. */
export interface UnsharedSession {
  agent: string;
  person: string;
  task: number | null;
  since: number;
}

interface Host {
  readonly sessions: Map<string, Session>;
  readonly admin: FakeAdmin;
  readonly tasks: FakeTasks;
  readonly spaces: { machineOf(agent: string): string };
  iso(): Timestamp;
}

export class FakeUnshared {
  /** The sessions taken back, as `node|agent`: they are no longer on the machine. */
  private taken = new Set<string>();
  private host: Host;

  constructor(host: Host) {
    this.host = host;
  }

  /** Whether agent has a session on node: its workspace is there and it was not taken back since. A take-back is forgotten once the
   * workspace is elsewhere. */
  hasSession(node: string, agent: string): boolean {
    const mark = `${node}|${agent}`;
    if (this.host.spaces.machineOf(agent) !== node) {
      this.taken.delete(mark);
      return false;
    }
    return !this.taken.has(mark);
  }

  /** node's sessions whose person its Share no longer allows, oldest first; the master's own machine too (every fake agent runs for the
   * owner, whose machine it is, so it has none). `under` reads a Share not yet written instead of the one in force. */
  on(node: string, under?: { mode: Share; with: string[] }): UnsharedSession[] {
    const { admin, sessions } = this.host;
    const allows = (): boolean => (under ? admin.shares.allowsUnder(node, OWNER, under) : admin.shares.allows(node, OWNER));
    return [...sessions.values()]
      .filter((s) => this.hasSession(node, s.fx.name) && !allows())
      .map((s) => ({ agent: s.fx.name, person: OWNER, task: s.fx.task?.id ?? null, since: Math.floor(Date.parse(s.since) / 1000) }))
      .sort((a, b) => a.since - b.since || a.agent.localeCompare(b.agent));
  }

  /** node.unshared_preview by `c`: the sessions on node that the Share named would no longer allow, the same rows node.status gives. */
  preview(c: Conn, p: Record<string, unknown>): { sessions: UnsharedSession[] } {
    const { node, share, share_with: people } = p;
    if (typeof node !== 'string' || !node) throw invalidParams("node is a machine's node id", 'node');
    if (share !== 'off' && share !== 'team' && share !== 'people') throw invalidParams('share is off, team or people', 'share');
    if (people !== undefined && !(Array.isArray(people) && people.every((k) => typeof k === 'string' && k)))
      throw invalidParams('share_with is a list of person keys', 'share_with');
    const own = this.host.admin.personOfNode(node);
    if (c.role !== 'owner' && (own === undefined || c.caller.key !== own))
      throw refused({ gate: 'person', reason: 'only the person whose machine it is, or the owner, takes sessions back from it' });
    return { sessions: this.on(node, { mode: share, with: (people as string[] | undefined) ?? [] }) };
  }

  /** Whether agent's session is taken back from the machine it was left on. */
  wasTaken(agent: string): boolean {
    return [...this.taken].some((mark) => mark.endsWith(`|${agent}`));
  }

  /** node.sessions.stop by `c`: the machine's own person, or the owner, takes back the named sessions its Share no longer allows. An agent
   * with no session there counts as taken (and is not listed), one whose person is still shared with refuses the whole call. */
  stop(c: Conn, p: Record<string, unknown>): { taken: string[] } {
    const node = p.node;
    const agents = p.agents;
    if (typeof node !== 'string' || !node || !Array.isArray(agents) || agents.some((a) => typeof a !== 'string' || !a))
      throw invalidParams("node is a machine's node id and agents the keys of its sessions to take back", 'agents');
    const own = this.host.admin.personOfNode(node);
    if (c.role !== 'owner' && (own === undefined || c.caller.key !== own))
      throw refused({ gate: 'person', reason: 'only the person whose machine it is, or the owner, takes sessions back from it' });
    const left = new Set(this.on(node).map((u) => u.agent));
    const keys = agents as string[];
    for (const key of keys) {
      if (!left.has(key) && this.hasSession(node, key))
        throw refused({ gate: 'still_shared', reason: `${this.host.admin.nodeName(node)} still shares with the person ${OWNER} runs for` });
    }
    const taken: string[] = [];
    for (const key of keys) {
      if (!left.has(key) || taken.includes(key)) continue;
      this.taken.add(`${node}|${key}`);
      taken.push(key);
      this.tell(key, node);
    }
    return { taken };
  }

  /** Its task is told the work goes on when a person moves it. */
  private tell(agent: string, node: string): void {
    const id = this.host.sessions.get(agent)?.fx.task?.id;
    if (id === undefined || !this.host.tasks.all().some((t) => t.id === id)) return;
    const text = `Taken back from ${this.host.admin.nodeName(node)} (it is no longer shared with the person it runs for); its work continues when a person moves it.`;
    this.host.tasks.comment({ p: { task: id, text }, op: 'add', person: OWNER });
  }
}

const kept = new WeakMap<object, FakeUnshared>();
/** The take-back state of daemon `d` (the daemon itself, whatever narrower view a caller holds of it), made at its first use. */
export function unsharedOf(d: object): FakeUnshared {
  let u = kept.get(d);
  if (!u) kept.set(d, (u = new FakeUnshared(d as Host)));
  return u;
}

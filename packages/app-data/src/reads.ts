// Every read method of the contract, once: what its cache entry is called and what keeps it fresh. A hook never builds a key by hand.
import type { Topic } from '@handline/client';
import { reads } from '#src/generated/reads.ts';

export type Key = readonly unknown[];

export interface ReadSpec {
  /** The second part of the key after the daemon id. */
  resource: string;
  /** The one param that names the entry (`agent.get` by agent); without it the whole params object is part of the key. */
  id?: string;
  /** The topic whose events keep this entry current; without one the entry is a snapshot and goes stale after 30 s. */
  feed?: Topic;
}

export { reads };

/** Reads that are not cache entries: the handshake, the subscription, the event log (the bridge reads events itself), the terminal stream, and the agent's own progress note (`hl progress`; no screen draws it). */
export const NOT_QUERIES = [
  'hello',
  'whoami',
  // A runner's own calls on its link to the master, for one of its agents.
  'node.forward',
  'node.copy.pull',
  'node.build.read',
  'node.launch',
  'node.agent_files',
  'node.turn',
  'node.transcript',
  'node.tokens',
  // The Mac app's report of its own version and ready update, from its main process.
  'app.state',
  'node.heartbeat',
  'node.handover',
  'node.outranked',
  // A runner's own: the founder at its terminal makes it the master (hl node promote).
  'node.promote',
  // A set-aside board's listing, read when the owner opens it and again after a put-back.
  'device.set_aside',
  // The people's GitHub connections, which no screen reads yet.
  'github.list',
  'subscribe',
  'unsubscribe',
  'events.feed',
  'progress.get',
  // An agent's window capture (hl screen) and the hook's question about shell screenshots: no screen draws them.
  'screen.list',
  'screen.shot',
  'screen.picture',
  'screen.policy',
  // An image's bytes are read once per image into an object URL (attachments.ts), not kept as a cache entry.
  'attachment.get',
  // A file's bytes by path are read in chunks for drawing or saving, as an attachment's are.
  'file.get',
  // Logins found on this Mac are read when onboarding's AI step opens (useFoundLogins), not kept.
  'accounts.discover',
  'terminal.attach',
  'terminal.history',
  'terminal.detach',
  // An agent's screen source is a stream like the terminal; screen.act is hl browser's own check before each verb, screen.status its list.
  'screen.attach',
  'screen.detach',
  'screen.act',
  'screen.status',
  // An agent's hl browser reads the web tab it drives and the app's web tabs.
  'webtab.mine',
  'webtab.list',
  // A shared document is a stream like the terminal: the editor holds it (doc.open, doc.pull catch-up, doc.close).
  'doc.open',
  'doc.pull',
  'doc.close',
  // Read by useLessons.
  'lessons.list',
  // An agent's role, standing context and memory notes: read by useAgentContext and useAgentMemory.
  'agent.context',
  'agent.memory',
  // The worktree pool's desks, read by useDesks.
  'desks.list',
  // The terminal's address (member); no screen reads it.
  'terminal.open',
  // `hl inbox` and `hl read`: an agent's queue and one request whole. The app draws the founder's inbox from inbox.list.
  'inbox.queue',
  'request.read',
  // `hl hook PermissionRequest`: an agent's session waiting on the founder's answer, which the app gives through prompt.answer.
  'permission.ask',
  // `hl land check`: a workspace's land_check before a push.
  'land.check',
  // `hl traffic`: what the network doors carried per kind of device. No screen reads it.
  'traffic.get',
  // `hl use`: an agent's wait for a lease, its giving back and --extend. No screen yet.
  'lease.take',
  'lease.release',
  'lease.extend',
  // `hl` reads a workspace's rules; no screen does.
  'workspace.rules',
  // `hl launch` asks the daemon for the command it becomes; not a read of state, and no screen calls it.
  'session.launch_prepare',
  // `hl detach` hands its agent's proof to the job it starts; no screen calls it.
  'session.adopt',
] as const;

export type ReadMethod = keyof typeof reads;

const hasParams = (p: unknown) => !!p && Object.values(p).some((v) => v !== undefined);

/** The cache key of one read: `['d', daemon, resource, id-or-params?]`. */
export function keyOf(daemon: string, method: ReadMethod, params?: unknown): Key {
  const spec: ReadSpec = reads[method];
  const base = ['d', daemon, spec.resource] as const;
  if (spec.id) return [...base, (params as Record<string, unknown>)[spec.id]];
  return hasParams(params) ? [...base, params] : base;
}

const resourceKey = (d: string, method: ReadMethod) => ['d', d, reads[method].resource] as const;

/** The named keys the event bridge and the writes patch. */
export const qk = {
  agents: (d: string) => keyOf(d, 'agents.list'),
  agent: (d: string, agent: string) => keyOf(d, 'agent.get', { agent }),
  status: (d: string) => keyOf(d, 'daemon.status'),
  accounts: (d: string) => keyOf(d, 'accounts.list'),
  /** Every inbox list, whatever its filter. */
  inboxes: (d: string) => resourceKey(d, 'inbox.list'),
  inbox: (d: string, filter?: object) => keyOf(d, 'inbox.list', filter),
  /** Every proposal list, whatever its filter. */
  hrs: (d: string) => resourceKey(d, 'proposal.list'),
  tasks: (d: string) => resourceKey(d, 'tasks.list'),
  task: (d: string, task: number) => keyOf(d, 'task.get', { task }),
  taskHistory: (d: string, task: number) => keyOf(d, 'task.history', { task }),
  taskTime: (d: string, task: number) => keyOf(d, 'task.time', { task }),
  /** Every read of a task's changes: all of them and each commit's, of every task. */
  taskChanges: (d: string) => resourceKey(d, 'task.changes'),
  prefs: (d: string) => keyOf(d, 'prefs.get'),
  prompts: (d: string, agent: string) => keyOf(d, 'prompt.list', { agent }),
  operation: (d: string, operation: string) => keyOf(d, 'operation.get', { operation }),
  chatMessages: (d: string, agent: string) => [...resourceKey(d, 'chat.messages'), agent] as const,
  transcript: (d: string, agent: string) => keyOf(d, 'chat.transcript', { agent }),
  /** A seat's conversation for one task (chat.transcript with task), apart from its agent-wide transcript. */
  workOf: (d: string, seat: string) => [...resourceKey(d, 'chat.transcript'), 'work', seat] as const,
  work: (d: string, seat: string, task: number) => [...qk.workOf(d, seat), task] as const,
  /** Every agent's lessons, and one agent's. */
  allLessons: (d: string) => ['d', d, 'lessons.list'] as const,
  lessons: (d: string, agent: string) => [...qk.allLessons(d), agent] as const,
  /** Every agent's role and standing context, and one agent's. */
  allContexts: (d: string) => ['d', d, 'agent.context'] as const,
  context: (d: string, agent: string) => [...qk.allContexts(d), agent] as const,
  /** Every agent's memory notes, and one agent's. */
  allMemory: (d: string) => ['d', d, 'agent.memory'] as const,
  memory: (d: string, agent: string) => [...qk.allMemory(d), agent] as const,
  /** Every project's desks list. */
  allDesks: (d: string) => ['d', d, 'desks.list'] as const,
  desks: (d: string, repo: string) => [...qk.allDesks(d), repo] as const,
  /** The task changes an agent made while this page is open (useTaskMade): heard, not read. */
  taskMade: (d: string, agent: string) => ['d', d, 'task-made', agent] as const,
  /** Everything of this daemon, for a gap or a reconnect. */
  all: (d: string) => ['d', d] as const,
  resource: resourceKey,
};

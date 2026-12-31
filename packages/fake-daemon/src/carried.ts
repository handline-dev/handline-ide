// What the fake's events carry beside their own data, as the daemon's do: an agent's detail after its row changed (agent.detail), and
// the Requests answers on a for_you event, every row carried, which a client takes as the change of all of them.
import type { Actor, Event, Notifications, Topic } from '@handline/contract';
import { viewerOf, type Conn } from '#src/conn.ts';
import type { FakeDaemon } from '#src/daemon.ts';
import { loginNeedFor } from '#src/loginneeds.ts';
import type { ModuleHost } from '#src/modules.ts';
import { OWNER } from '#src/names.ts';
import { preferenceRecipient } from '#src/proposals.ts';
import { requestsView } from '#src/requestsview.ts';
import { detail, view } from '#src/session.ts';

type Row = { task: number | null; source?: string; id?: string };

/** A Requests row's key, as the daemon keys it: a macOS ask is a row of its own beside its task's. */
const keyOf = (r: Row) => (r.task != null && r.source !== 'macos' ? `t${r.task}` : `${r.source ?? ''}:${r.id ?? ''}`);

function sections(answer: Record<string, unknown>, names: string[]) {
  const order: Record<string, string[]> = {};
  const rows: Record<string, Record<string, Row>> = {};
  for (const n of names) {
    const list = (answer[n] ?? []) as Row[];
    order[n] = list.map(keyOf);
    rows[n] = Object.fromEntries(list.map((r) => [keyOf(r), r]));
  }
  return { order, rows };
}

/** A for_you event's data with its RequestsChange, the answer of requests.view (decided page 10) now, every row in it; one that tells an
 * item opened or closed has the count of the turn too. */
function forYouCarried(d: ModuleHost, { type, data }: Event, person: string): Record<string, unknown> {
  const v = requestsView(d, {}, person) as Record<string, unknown> & { counts: { turn: number } };
  const requests = {
    view: {
      ...sections(v, ['turn', 'alerts', 'running', 'later']),
      counts: v.counts,
      decided: v.decided,
      decided_more: v.decided_more,
      ended: v.ended,
      in_progress: v.in_progress,
    },
  };
  return { ...data, ...(type !== 'for_you.changed' && { count: v.counts.turn }), requests };
}

// Keep the routing and request snapshots with the logged event for live delivery and replay.
const eventRecipients = new WeakMap<Event, string>();
const requestSnapshots = new WeakMap<Event, Map<string, Record<string, unknown>>>();

function carryRequests(d: ModuleHost, event: Event): void {
  if (event.topic !== 'for_you' || event.type === 'for_you.notice') return;
  const recipient = eventRecipients.get(event);
  const people = recipient === undefined ? new Set([OWNER, '']) : new Set([recipient]);
  if (recipient === undefined) {
    for (const proposal of d.script.proposals.proposals) {
      const person = preferenceRecipient(proposal);
      if (person !== undefined) people.add(person);
    }
  }
  requestSnapshots.set(event, new Map([...people].map((person) => [person, forYouCarried(d, event, person)])));
}

function eventForViewer(event: Event, conn: Conn): Event | null {
  const person = viewerOf(conn);
  const recipient = eventRecipients.get(event);
  if (recipient !== undefined && recipient !== person) return null;
  const requests = requestSnapshots.get(event);
  if (requests) return { ...event, data: requests.get(person) ?? requests.get('') ?? event.data };
  if (event.type === 'agent.changed') return { ...event, data: loginNeedFor(event.data, person) };
  return event;
}

export type EventFields = {
  agent?: string;
  actor?: Actor;
  title?: string;
  target?: Event['target'];
  data?: Record<string, unknown>;
  recipient?: string;
};

export function publishEvent(
  d: FakeDaemon,
  { conns, seeded }: { conns: Iterable<Conn>; seeded: boolean },
  { topic, type, ...fields }: EventFields & { topic: Topic; type: string },
): void {
  const entry = {
    topic,
    type,
    at: d.iso(),
    actor: fields.actor ?? null,
    agent: fields.recipient ?? fields.agent ?? null,
    title: fields.title ?? null,
    target: fields.target ?? (fields.agent ? { screen: 'agent', id: fields.agent } : null),
    data: fields.data ?? {},
  };
  // Devices are live only, with cursor 0 and no log entry.
  const event = topic === 'devices' || topic === 'device_asks' ? { cursor: 0, ...entry } : d.log.append(entry);
  if (fields.recipient !== undefined) eventRecipients.set(event, fields.recipient);
  if (seeded) carryRequests(d, event);
  for (const conn of conns) deliverEvent(d, conn, event);
}

export function deliverEvent(d: FakeDaemon, conn: Conn, event: Event): void {
  if (!conn.topics?.has(event.topic)) return;
  if (event.topic === 'device_asks' && event.agent !== conn.caller.key) return;
  const visible = eventForViewer(event, conn);
  if (visible) d.notify(conn, 'event', visible);
}

/** Sends the events after `since` again; they follow the subscribe reply, never precede it. As the daemon does, a subscribe
 * naming an agent is replayed, and counted, that agent's events and those of no agent. */
export function replayEvents(d: FakeDaemon, c: Conn, params: Record<string, unknown>): void {
  const { since, agent } = params as { since?: number; agent?: string };
  if (since === undefined) return;
  const missed = d.log.after(since, (e) => !!c.topics?.has(e.topic) && (!agent || e.agent === null || e.agent === agent));
  if (!missed) d.notify(c, 'gap', { reason: 'retention', cursor: d.log.head } satisfies Notifications['gap']);
  else for (const e of missed) deliverEvent(d, c, e);
}

/** agent.detail's data: what agent.get adds to the agent's row, with its key; null for an agent the fake does not run. */
export function detailCarried(
  d: ModuleHost & { spaces: { modeOf(agent: string): 'terminal' | 'chat' } },
  agent: string,
): Record<string, unknown> | null {
  const s = d.sessions.get(agent);
  if (!s) return null;
  const row = view(s, d.tasks) as unknown as Record<string, unknown>;
  const all = detail(s, d, d.spaces.modeOf(agent)) as unknown as Record<string, unknown>;
  return { key: agent, ...Object.fromEntries(Object.entries(all).filter(([k]) => !(k in row))) };
}

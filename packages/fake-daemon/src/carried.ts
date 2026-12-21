// What the fake's events carry beside their own data, as the daemon's do: an agent's detail after its row changed (agent.detail), and
// the Requests answers on a for_you event, every row carried, which a client takes as the change of all of them.
import type { Event } from '@handline/contract';
import { viewerOf, type Conn } from '#src/conn.ts';
import { loginNeedFor } from '#src/loginneeds.ts';
import type { ModuleHost } from '#src/modules.ts';
import { OWNER } from '#src/names.ts';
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
    view: { ...sections(v, ['turn', 'alerts', 'running', 'later']), counts: v.counts, decided: v.decided, decided_more: v.decided_more },
  };
  return { ...data, ...(type !== 'for_you.changed' && { count: v.counts.turn }), requests };
}

// All fake agents belong to OWNER. Keep both snapshots with the event for live delivery and replay.
const requestSnapshots = new WeakMap<Event, { owner: Record<string, unknown>; other: Record<string, unknown> }>();

export function carryRequests(d: ModuleHost, event: Event): void {
  if (event.topic !== 'for_you' || event.type === 'for_you.notice') return;
  requestSnapshots.set(event, { owner: forYouCarried(d, event, OWNER), other: forYouCarried(d, event, '') });
}

export function eventForViewer(event: Event, conn: Conn): Event {
  const person = viewerOf(conn);
  const requests = requestSnapshots.get(event);
  if (requests) return { ...event, data: person === OWNER ? requests.owner : requests.other };
  if (event.type === 'agent.changed') return { ...event, data: loginNeedFor(event.data, person) };
  return event;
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

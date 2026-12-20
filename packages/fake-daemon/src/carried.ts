// What the fake's events carry beside their own data, as the daemon's do: an agent's detail after its row changed (agent.detail), and
// the Requests answers on a for_you event, every row carried, which a client takes as the change of all of them.
import type { ModuleHost } from '#src/modules.ts';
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
export function forYouCarried(d: ModuleHost, type: string, data?: Record<string, unknown>): Record<string, unknown> {
  const v = requestsView(d, {}) as Record<string, unknown> & { counts: { turn: number } };
  const requests = {
    view: { ...sections(v, ['turn', 'alerts', 'running', 'later']), counts: v.counts, decided: v.decided, decided_more: v.decided_more },
  };
  return { ...data, ...(type !== 'for_you.changed' && { count: v.counts.turn }), requests };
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

// What the fake's events carry beside their own data, as the daemon's do: an agent's detail after its row changed (agent.detail), and
// the Requests answers on a for_you event, every row carried, which a client takes as the change of all of them.
import type { ModuleHost } from '#src/modules.ts';
import { pendingNow, requestsView } from '#src/requestsview.ts';
import { detail, view } from '#src/session.ts';

type Row = { task: number | null; source?: string; id?: string };

const keyOf = (r: Row) => (r.task != null ? `t${r.task}` : `${r.source ?? ''}:${r.id ?? ''}`);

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

/** RequestsChange: the answers of requests.view (decided page 10) and requests.pending now, every row in it. */
export function requestsCarried(d: ModuleHost): Record<string, unknown> {
  const v = requestsView(d, {}) as Record<string, unknown>;
  const p = pendingNow(d) as Record<string, unknown>;
  return {
    view: { ...sections(v, ['turn', 'alerts', 'later']), counts: v.counts, decided: v.decided, decided_more: v.decided_more },
    pending: sections(p, ['answer', 'comments']),
  };
}

/** agent.detail's data: what agent.get adds to the agent's row, with its key; null for an agent the fake does not run. */
export function detailCarried(
  d: ModuleHost & { spaces: { modeOf(agent: string): 'terminal' | 'chat' } },
  agent: string,
): Record<string, unknown> | null {
  const s = d.sessions.get(agent);
  if (!s) return null;
  const row = view(s, d.tasks) as unknown as Record<string, unknown>;
  const all = detail(s, d.tasks, d.spaces.modeOf(agent)) as unknown as Record<string, unknown>;
  return { key: agent, ...Object.fromEntries(Object.entries(all).filter(([k]) => !(k in row))) };
}

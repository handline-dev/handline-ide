// The Requests row of an agent the daemon has stopped trying to run while open work waits on it, as the daemon makes it.
import type { RequestsViewRow } from '@handline/contract';
import type { ModuleHost } from '#src/modules.ts';
import { identOf } from '#src/names.ts';
import { loginRequests } from '#src/loginneeds.ts';

export function stoppedRequests(
  d: ModuleHost,
  person: string,
  rows: readonly Pick<RequestsViewRow, 'offline_device'>[],
): RequestsViewRow[] {
  const all = d.tasks.all();
  const open = (state: string) => state !== 'done' && state !== 'discarded';
  const offline = new Set(rows.flatMap((r) => r.offline_device?.tasks.map((t) => t.task) ?? []));
  const loggedIn = new Set(loginRequests(d.sessions.values(), person).flatMap((r) => r.agents ?? []));
  return [...d.sessions.values()].flatMap((s) => {
    const { stop } = s;
    const { name, owner } = identOf(s.fx.name);
    if (!stop || owner !== person || loggedIn.has(s.fx.name)) return [];
    const tasks = all
      .filter(
        (t) =>
          (t.acting ?? t.to) === s.fx.name && // the agent whose turn is on the task, as the daemon's acting reads it
          (t.state === 'queued' || t.state === 'doing') &&
          !offline.has(t.id) &&
          !t.blockers.some((b) => open(all.find((x) => x.id === b.task)?.state ?? 'done')),
      )
      .map((t) => t.id);
    if (!tasks.length) return [];
    return [
      {
        task: null,
        title: `${name} ${stop.kind === 'stuck' ? 'stopped answering' : "didn't start"}`,
        kind: 'decide' as const,
        items: [],
        unread: 0,
        first_unread: null,
        last_at: stop.since,
        source: 'stopped_agent' as const,
        id: `${s.fx.name}@${Math.floor(Date.parse(stop.since) / 1000)}`,
        agent: s.fx.name,
        ask: null,
        warning: null,
        stopped_agent: { agent: s.fx.name, kind: stop.kind, since: stop.since, tasks },
        state: null,
        my_turn: false,
        need: 'decision' as const,
        proposal: null,
        new: false,
        workspace: null,
      },
    ];
  });
}

// requests.view on the fake: requests.pending's rows in the sections the daemon decides (turn, later), the founder's decisions, the counts.
import type { Prefs, Proposal, Task } from '@handline/contract';
import { invalidParams } from '#src/errors.ts';
import type { ModuleHost } from '#src/modules.ts';
import type { Pending } from '#src/taskcomments.ts';

const SETTLED = new Set(['approved', 'rejected', 'apply_failed']);

/** NavPrefs.later's value: back at `until`, or when the task `after_task` ends. */
type Later = { until?: string; after_task?: number };

/** Whether the deferral still holds at `now`: its time is ahead, or its task is open. */
const holds = (l: Later | undefined, now: string, open: (task: number) => boolean): boolean =>
  !!l && (l.until ? Date.parse(l.until) > Date.parse(now) : l.after_task ? open(l.after_task) : false);

export function requestsView(d: ModuleHost, p: Record<string, unknown>): unknown {
  const limit = p.decided_limit ?? 10;
  if (!Number.isInteger(limit) || (limit as number) < 1 || (limit as number) > 200)
    throw invalidParams('decided_limit is a number from 1 to 200', 'decided_limit');
  const later = ((d.admin.prefs.call('prefs.get', {}, () => ({})) as Prefs).nav.later ?? {}) as unknown as Record<string, Later>;
  const tasks = d.tasks.list({ all: true, limit: 500 }).items as Task[];
  const open = (id: number) => tasks.some((t) => t.id === id && t.state !== 'done' && t.state !== 'discarded');
  const proposals = d.script.proposals.proposals;
  const now = d.iso();
  const row = (r: Pending, back?: Later) => {
    const t = r.task === null ? undefined : tasks.find((x) => x.id === r.task);
    const top = t?.turns?.at(-1);
    return {
      ...r,
      state: t?.state ?? null,
      my_turn: !!t && open(t.id) && top?.agent === 'p1',
      proposal: (r.source === 'proposal' && proposals.find((x) => String(x.id) === r.id)) || null,
      drafts: r.kind === 'run' && t ? tasks.filter((x) => x.parent === t.id) : [],
      ...(back && { later: back }),
    };
  };
  const turn: ReturnType<typeof row>[] = [];
  const put: ReturnType<typeof row>[] = [];
  for (const r of d.tasks.pending().answer) {
    if (r.kind === 'note') continue;
    const back = r.source && r.id ? later[`${r.source}:${r.id}`] : undefined;
    if (holds(back, now, open)) put.push(row(r, back));
    else turn.push(row(r));
  }
  const page = d.tasks.list({ decided_since: new Date(0).toISOString(), order: 'decided', limit }) as { items: Task[]; more?: boolean };
  const decided = page.items.flatMap((t) =>
    t.decided
      ? [
          {
            kind: 'task',
            at: t.decided.at,
            task: { id: t.id, title: t.title, to: t.to, state: t.state, decided: t.decided },
            proposal: null,
          },
        ]
      : [],
  );
  const settled = proposals
    .filter((x: Proposal) => SETTLED.has(x.state) && x.settled)
    .map((x: Proposal) => ({ kind: 'proposal', at: x.settled!, task: null, proposal: x }));
  const all = [...decided, ...settled].sort((a, b) => b.at.localeCompare(a.at));
  return {
    turn,
    later: put,
    // the newest limit of both, as the daemon has it
    decided: all.slice(0, limit as number),
    decided_more: !!page.more || all.length > (limit as number),
    counts: { turn: turn.length, unseen_results: d.requests.unseen().length },
  };
}

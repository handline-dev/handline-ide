// requests.view on the fake: requests.pending's rows in the sections the daemon decides (turn, alerts, later), the founder's decisions, the counts.
import type { Prefs, Proposal, RequestsViewRow, Task } from '@handline/contract';
import { invalidParams } from '#src/errors.ts';
import type { ModuleHost } from '#src/modules.ts';
import { identOf } from '#src/names.ts';
import type { Pending } from '#src/taskcomments.ts';
import { hiredFrom } from '#src/tempview.ts';

const SETTLED = new Set(['approved', 'rejected']);

/** NavPrefs.later's value: back at `until`, or when the task `after_task` ends. */
type Later = { until?: string; after_task?: number };

/** Whether the deferral still holds at `now`: its time is ahead, or its task is open. */
const holds = (l: Later, now: string, open: (task: number) => boolean): boolean =>
  l.until ? Date.parse(l.until) > Date.parse(now) : l.after_task ? open(l.after_task) : false;

const openOf = (tasks: Task[]) => (id: number) => tasks.some((t) => t.id === id && t.state !== 'done' && t.state !== 'discarded');

/** requests.pending's rows split as the daemon splits them: a row put off while its later holds leaves the answer for `later`; a note is
 * news and is never put off. */
function split(d: ModuleHost) {
  const later = ((d.admin.prefs.call('prefs.get', {}, () => ({})) as Prefs).nav.later ?? {}) as unknown as Record<string, Later>;
  const open = openOf(d.tasks.list({ all: true, limit: 500 }).items);
  const now = d.iso();
  const p = d.tasks.pending();
  const answer: Pending[] = [];
  const put: (Pending & { later: Later })[] = [];
  for (const r of p.answer) {
    const back = r.kind !== 'note' && r.source && r.id ? later[`${r.source}:${r.id}`] : undefined;
    if (back && holds(back, now, open)) put.push({ ...r, later: back });
    else answer.push(r);
  }
  return { ...p, answer, later: put };
}

/** requests.pending: the split's answer, without the later rows requests.view alone shows. */
export function pendingNow(d: ModuleHost): unknown {
  const { later: _, ...p } = split(d);
  return p;
}

export function requestsView(d: ModuleHost, p: Record<string, unknown>): unknown {
  const limit = p.decided_limit ?? 10;
  if (!Number.isInteger(limit) || (limit as number) < 1 || (limit as number) > 200)
    throw invalidParams('decided_limit is a number from 1 to 200', 'decided_limit');
  const tasks = d.tasks.list({ all: true, limit: 500 }).items;
  const open = openOf(tasks);
  const proposals = d.script.proposals.proposals;
  const ready = new Set(d.tasks.all().flatMap((t) => (t.review?.ready ? [t.id] : [])));
  const row = (r: Pending, back?: Later) => {
    const t = r.task === null ? undefined : tasks.find((x) => x.id === r.task);
    const top = t?.turns?.at(-1);
    return {
      ...r,
      state: t?.state ?? null,
      my_turn: !!t && open(t.id) && top?.agent === 'p1',
      need: needOf(r, r.task !== null && ready.has(r.task)),
      proposal: (r.source === 'proposal' && proposals.find((x) => String(x.id) === r.id)) || null,
      new: r.task !== null && r.unread > 0,
      workspace: workspaceOf(d, r, t),
      ...(back && { later: back }),
    };
  };
  const pending = split(d);
  const rows = pending.answer.filter((r) => r.kind !== 'note').map((r) => row(r));
  // a draft he parked is not his turn: its question shows when he opens it
  const turn = rows.filter((r) => r.need !== 'alert' && r.state !== 'draft');
  const alerts = rows.filter((r) => r.need === 'alert');
  const put = pending.later.map((r) => row(r, r.later));
  // a decided task is new when its result is unseen: the fake keeps that per request
  const fresh = new Set(d.requests.unseen().map((r) => r.task));
  const freshDecided = tasks.filter((t) => t.decided && fresh.has(t.id)).length;
  const page = d.tasks.list({ decided_since: new Date(0).toISOString(), order: 'decided', limit }) as { items: Task[]; more?: boolean };
  const decided = page.items.flatMap((t) =>
    t.decided
      ? [
          {
            kind: 'task',
            at: t.decided.at,
            task: { id: t.id, title: t.title, to: t.to, state: t.state, decided: t.decided },
            proposal: null,
            warning: null,
            new: fresh.has(t.id),
          },
        ]
      : [],
  );
  const settled = proposals
    .filter((x: Proposal) => SETTLED.has(x.state) && x.settled && x.run?.state !== 'running')
    .map((x: Proposal) => ({ kind: 'proposal', at: x.settled!, task: null, proposal: x, warning: null, new: false }));
  // newest first, so answers at one time keep the daemon's order
  const answered = [...d.tasks.answers]
    .reverse()
    .map((w) => ({ kind: 'warning', at: w.at, task: null, proposal: null, warning: w, new: false }));
  const all = [...decided, ...settled, ...answered].sort((a, b) => b.at.localeCompare(a.at));
  return {
    turn,
    alerts,
    later: put,
    // the newest limit of all, as the daemon has it
    decided: all.slice(0, limit as number),
    decided_more: !!page.more || all.length > (limit as number),
    counts: {
      turn: turn.length,
      by: Object.fromEntries(NEEDS.map((n) => [n, turn.filter((r) => r.need === n).length])),
      new: [...rows, ...put].filter((r) => r.new).length + freshDecided,
      workspaces: byWorkspace(turn),
    },
  };
}

/** RequestsViewRow.workspace: the key of the workspace of the first known of the row's task's owner, the agent that asks and the
 * task's opener; null for a person's or the machine's, or a retired agent's, as the daemon has no agent row for it. */
function workspaceOf(d: ModuleHost, r: Pending, t: Task | undefined): string | null {
  const asker = typeof r.agent === 'string' ? r.agent : '';
  const key = (t ? [t.to, asker, t.from] : [asker]).find((a) => d.sessions.has(a));
  const ws = key === undefined ? undefined : identOf(key, hiredFrom(d.sessions, key)).workspace;
  return ws !== undefined && d.spaces.list().some((w) => w.key === ws) ? ws : null;
}

/** counts.workspaces: the turn rows by their workspace; a row of none is in none. */
function byWorkspace(turn: { workspace: string | null }[]): Record<string, number> {
  const out: Record<string, number> = {};
  for (const r of turn) if (r.workspace !== null) out[r.workspace] = (out[r.workspace] ?? 0) + 1;
  return out;
}

const NEEDS = ['approval', 'decision', 'question', 'permission', 'proposal'] as const;

/** RequestsViewRow.need, as the daemon decides it; ready, the row's task waits for the founder's Approve. */
function needOf(r: Pending, ready: boolean): RequestsViewRow['need'] {
  if (r.kind === 'warning') return 'alert';
  if (r.source === 'proposal') return 'proposal';
  if (r.kind === 'allow') return 'permission';
  if (r.kind === 'ask') return 'question';
  return ready ? 'approval' : 'decision';
}

/** report.day on the fake: today's finished tasks, their spend and the costliest. */
export function dayReport(d: ModuleHost): unknown {
  const day = d.iso().slice(0, 10);
  const rows = d.tasks.all();
  const today = rows.filter((t) => (t.done ?? '').startsWith(day) && t.state === 'done');
  const spent = rows.filter((t) => t.spend?.usd).sort((a, b) => (b.spend?.usd ?? 0) - (a.spend?.usd ?? 0));
  const top = spent[0];
  return {
    day,
    finished: today.length,
    usd: Math.round(spent.reduce((n, t) => n + (t.spend?.usd ?? 0), 0) * 100) / 100,
    costliest: top ? { task: top.id, title: top.title, usd: top.spend?.usd ?? 0 } : null,
  };
}

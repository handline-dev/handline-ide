// requests.view on the fake: requests.pending's rows in the sections the daemon decides (turn, later), the founder's decisions, the counts.
import type { Prefs, Proposal, Task } from '@handline/contract';
import { invalidParams } from '#src/errors.ts';
import type { ModuleHost } from '#src/modules.ts';
import type { Pending } from '#src/taskcomments.ts';

const SETTLED = new Set(['approved', 'rejected', 'apply_failed']);

/** NavPrefs.later's value: back at `until`, or when the task `after_task` ends. */
type Later = { until?: string; after_task?: number };

/** Whether the deferral still holds at `now`: its time is ahead, or its task is open. */
const holds = (l: Later, now: string, open: (task: number) => boolean): boolean =>
  l.until ? Date.parse(l.until) > Date.parse(now) : l.after_task ? open(l.after_task) : false;

const openOf = (tasks: Task[]) => (id: number) => tasks.some((t) => t.id === id && t.state !== 'done' && t.state !== 'discarded');

/** requests.pending's rows split as the daemon splits them: a row put off while its later holds leaves the answer and its count for
 * `later`; a note is news and is never put off. */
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
  return { ...p, answer, later: put, counts: { ...p.counts, answer: p.counts.answer - put.length } };
}

/** requests.pending: the split's answer and counts, without the later rows requests.view alone shows. */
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
  const row = (r: Pending, back?: Later) => {
    const t = r.task === null ? undefined : tasks.find((x) => x.id === r.task);
    const top = t?.turns?.at(-1);
    return {
      ...r,
      state: t?.state ?? null,
      my_turn: !!t && open(t.id) && top?.agent === 'p1',
      proposal: (r.source === 'proposal' && proposals.find((x) => String(x.id) === r.id)) || null,
      new: r.task !== null && r.unread > 0,
      ...(back && { later: back }),
    };
  };
  const pending = split(d);
  const turn = pending.answer.filter((r) => r.kind !== 'note').map((r) => row(r));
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
    .filter((x: Proposal) => SETTLED.has(x.state) && x.settled)
    .map((x: Proposal) => ({ kind: 'proposal', at: x.settled!, task: null, proposal: x, warning: null, new: false }));
  // newest first, so answers at one time keep the daemon's order
  const answered = [...d.tasks.answers]
    .reverse()
    .map((w) => ({ kind: 'warning', at: w.at, task: null, proposal: null, warning: w, new: false }));
  const all = [...decided, ...settled, ...answered].sort((a, b) => b.at.localeCompare(a.at));
  return {
    turn,
    later: put,
    // the newest limit of all, as the daemon has it
    decided: all.slice(0, limit as number),
    decided_more: !!page.more || all.length > (limit as number),
    counts: { turn: turn.length, new: [...turn, ...put].filter((r) => r.new).length + freshDecided },
  };
}

/** report.day on the fake: today's finished tasks, their spend and the costliest, and the founder's turn split as requests.view shows it. */
export function dayReport(d: ModuleHost): unknown {
  const day = d.iso().slice(0, 10);
  const rows = d.tasks.all();
  const today = rows.filter((t) => (t.done ?? '').startsWith(day) && t.state === 'done');
  const spent = rows.filter((t) => t.spend?.usd).sort((a, b) => (b.spend?.usd ?? 0) - (a.spend?.usd ?? 0));
  const top = spent[0];
  const turn = split(d).answer.filter((r) => r.kind !== 'note');
  const approve = turn.filter((r) => r.task !== null && rows.find((t) => t.id === r.task)?.review?.ready).length;
  return {
    day,
    finished: today.length,
    usd: Math.round(spent.reduce((n, t) => n + (t.spend?.usd ?? 0), 0) * 100) / 100,
    costliest: top ? { task: top.id, title: top.title, usd: top.spend?.usd ?? 0 } : null,
    waits: { total: turn.length, approve, questions: turn.length - approve },
  };
}

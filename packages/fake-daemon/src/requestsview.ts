// requests.view on the fake: what waits on the founder in the sections the daemon decides (turn, alerts, running, later), the founder's decisions, the counts.
import type { Proposal, RequestsViewRow, Task } from '@handline/contract';
import { invalidParams } from '#src/errors.ts';
import { loginRequests } from '#src/loginneeds.ts';
import { offlineRequests } from '#src/offlinerequests.ts';
import { FOUNDER } from '#src/founder.ts';
import type { ModuleHost } from '#src/modules.ts';
import { identOf, OWNER } from '#src/names.ts';
import type { PutOff } from '#src/prefs.ts';
import type { Pending } from '#src/taskcomments.ts';
import { hiredFrom } from '#src/tempview.ts';

const SETTLED = new Set(['approved', 'rejected']);

/** NavPrefs.later's value: back at `until`, or when the task `after_task` ends. */
type Later = { until?: string; after_task?: number };

const openOf = (tasks: Task[]) => (id: number) => tasks.some((t) => t.id === id && t.state !== 'done' && t.state !== 'discarded');

/** Whether a put-off still holds row `r` (later), and else when it came back (last_at), as the daemon's putOff has it. The founder's entry
 * says, for the ask it was given for: a newer ask ends it. With none, the time the agent dated the ask from does. */
function putOff(r: Pending, entry: PutOff | undefined, { now, tasks }: { now: string; tasks: Task[] }): { later?: Later; last_at: string } {
  const { last_at, asked = last_at, from } = r;
  const stands = !!entry && Date.parse(entry.at) >= Date.parse(asked);
  if (entry && !stands && !from) return { last_at: asked };
  const task = stands ? entry.after_task : undefined;
  if (task !== undefined && openOf(tasks)(task)) return { later: { after_task: task }, last_at };
  const back = !stands ? from : task === undefined ? entry.until : tasks.find((t) => t.id === task)?.done;
  if (!back) return { last_at };
  if (Date.parse(back) > Date.parse(now)) return { later: { until: back }, last_at };
  return { last_at: Date.parse(back) > Date.parse(last_at) ? back : last_at };
}

/** What waits split as the daemon splits it: the rows of the answer, newest first, and those put off, the soonest back first. */
function split(d: ModuleHost, person: string) {
  const tasks = d.tasks.list({ all: true, limit: 500 }).items;
  const now = d.iso();
  const answer: Pending[] = [];
  const put: (Pending & { later: Later })[] = [];
  for (const r of [...d.tasks.pending(person), ...offlineRequests(d, person)]) {
    const { asked: _asked, from: _from, ...row } = r;
    const { later, last_at } = putOff(r, d.admin.prefs.putOff(`${r.source}:${r.id}`), { now, tasks });
    if (later) put.push({ ...row, later });
    else answer.push({ ...row, last_at });
  }
  const back = (r: { later: Later }) => r.later.until ?? '~'; // one that waits for a task last
  return {
    answer: answer.sort((a, b) => b.last_at.localeCompare(a.last_at)),
    later: put.sort((a, b) => back(a).localeCompare(back(b))),
  };
}

/** The tasks whose For you row is put off, with its Later, and the drafts of such a story with the story's: what Task.waiting and
 * AgentView.waits_on say of a task, as the daemon decides it once. */
export function putOffTasks(d: ModuleHost): Map<number, Later> {
  const later = new Map(split(d, OWNER).later.flatMap((r) => (r.source === 'task' && r.task !== null ? [[r.task, r.later] as const] : [])));
  for (const t of d.tasks.all())
    if (t.state === 'draft' && t.parent !== null && later.has(t.parent) && !later.has(t.id)) later.set(t.id, later.get(t.parent)!);
  return later;
}

export function requestsView(d: ModuleHost, p: Record<string, unknown>, person: string): unknown {
  const limit = p.decided_limit ?? 10;
  if (!Number.isInteger(limit) || (limit as number) < 1 || (limit as number) > 200)
    throw invalidParams('decided_limit is a number from 1 to 200', 'decided_limit');
  const tasks = d.tasks.list({ all: true, limit: 500 }).items;
  const open = openOf(tasks);
  const book = d.script.proposals;
  const proposals = book.visibleTo(person).map((p) => book.view(p));
  const ready = new Set(d.tasks.all().flatMap((t) => (t.review?.ready ? [t.id] : [])));
  const row = (r: Pending, back?: Later) => {
    const t = r.task === null ? undefined : tasks.find((x) => x.id === r.task);
    const top = t?.turns?.at(-1);
    return {
      ...r,
      state: t?.state ?? null,
      my_turn: !!t && open(t.id) && top?.agent === FOUNDER,
      need: needOf(r, r.task !== null && ready.has(r.task), proposals),
      proposal: (r.source === 'proposal' && proposals.find((x) => String(x.id) === r.id)) || null,
      new: r.task !== null && r.unread > 0,
      workspace: workspaceOf(d, r, t),
      ...(r.task !== null && d.requests.pulls.has(r.task) && { pull: d.requests.pulls.get(r.task) }),
      ...(back && { later: back }),
    };
  };
  const pending = split(d, person);
  const rows = pending.answer.map((r) => row(r));
  const turn = [...rows.filter((r) => r.need !== 'alert' && r.need !== 'running'), ...loginRequests(d.sessions.values(), person)].sort(
    (a, b) => b.last_at.localeCompare(a.last_at),
  );
  const alerts = rows.filter((r) => r.need === 'alert');
  const running = rows.filter((r) => r.need === 'running');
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
  // the founder's ended requests they have not opened: here the newest finished tasks nobody decided on
  const ended = tasks
    .filter((t) => !t.decided && (t.state === 'done' || t.state === 'discarded'))
    .slice(-3)
    .reverse()
    .map((t) => ({ task: t.id, title: t.title, state: t.state, at: t.done ?? t.created, by: t.to, line: t.evidence ?? '', unseen: true }));
  const all = [...decided, ...settled, ...answered].sort((a, b) => b.at.localeCompare(a.at));
  return {
    turn,
    alerts,
    running,
    later: put,
    ended,
    // the newest limit of all, as the daemon has it
    decided: all.slice(0, limit as number),
    decided_more: !!page.more || all.length > (limit as number),
    counts: {
      turn: turn.length,
      by: Object.fromEntries(NEEDS.map((n) => [n, turn.filter((r) => r.need === n).length])),
      new: rows.filter((r) => r.new).length + freshDecided,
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
function needOf(r: Pending, ready: boolean, proposals: readonly Proposal[]): RequestsViewRow['need'] {
  if (r.kind === 'warning') return 'alert';
  if (r.source === 'proposal') return proposals.find((x) => String(x.id) === r.id)?.state === 'open' ? 'proposal' : 'running';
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

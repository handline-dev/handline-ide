// requests.view on the fake: what waits on the founder in the sections the daemon decides (turn, alerts, running, later), the founder's decisions, the counts.
import type { Proposal, RequestsViewRow, Task } from '@handline/contract';
import { invalidParams } from '#src/errors.ts';
import { loginRequests } from '#src/loginneeds.ts';
import { stoppedRequests } from '#src/stoppedagents.ts';
import { offlineRequests } from '#src/offlinerequests.ts';
import { FOUNDER } from '#src/founder.ts';
import { inProgress } from '#src/requestprogress.ts';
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
  const tasks = everyTask(d);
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
  const tasks = everyTask(d);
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
  const turn = [
    ...rows.filter((r) => r.need !== 'alert' && r.need !== 'running'),
    ...loginRequests(d.sessions.values(), person),
    ...stoppedRequests(d, person, rows),
  ].sort((a, b) => b.last_at.localeCompare(a.last_at));
  const alerts = rows.filter((r) => r.need === 'alert');
  const running = rows.filter((r) => r.need === 'running');
  const put = pending.later.map((r) => row(r, r.later));
  const later = putOffTasks(d);
  const working = inProgress(d, {
    person,
    tasks,
    later: (root) => {
      const top = root.turns?.at(-1);
      // a put-off given before the person was last asked no longer stands
      const last_at = top?.agent === person ? top.since : new Date(0).toISOString();
      const asked = { source: 'task', id: String(root.id), last_at } as Pending;
      return later.has(root.id) || !!putOff(asked, d.admin.prefs.putOff(`task:${root.id}`), { now: d.iso(), tasks }).later;
    },
    workspace: (root) => workspaceOf(d, { agent: null } as Pending, root),
  });
  const going = new Set(working.map((r) => r.task));
  const { ended, unseen } = endedRequests(d, tasks, { going, person });
  // a decided task is new when its result is unseen: the fake keeps that per request
  const multiplePeople = d.people.list().people.filter((p) => !p.removed && p.invited_until === null).length > 1;
  const fresh = new Set(
    d.requests.unseen(person).flatMap((r) => {
      const root = tasks.find((t) => t.id === r.task);
      return going.has(r.task) || (multiplePeople && root?.requested_by !== person) ? [] : [r.task];
    }),
  );
  const news = new Set([...tasks.filter((t) => t.decided && fresh.has(t.id)).map((t) => t.id), ...unseen]).size;
  // an ended request not yet seen is only in ended; its decision comes back once seen
  const page = d.tasks.list({ decided_since: new Date(0).toISOString(), order: 'decided', limit: (limit as number) + unseen.size }) as {
    items: Task[];
    more?: boolean;
  };
  const decided = page.items.flatMap((t) =>
    t.decided && !unseen.has(t.id)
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
  // an answer is listed for the person who gave it only; a caller that is no person reads the owner's
  const answered = d.tasks.answers
    .filter((a) => a.by === (person || OWNER))
    .reverse()
    .map(({ warning: w }) => ({ kind: 'warning', at: w.at, task: null, proposal: null, warning: w, new: false }));
  const all = [...decided, ...settled, ...answered].sort((a, b) => b.at.localeCompare(a.at));
  return {
    turn,
    alerts,
    running,
    later: put,
    in_progress: working,
    ended,
    // the newest limit of all, as the daemon has it
    decided: all.slice(0, limit as number),
    decided_more: !!page.more || all.length > (limit as number),
    counts: {
      turn: turn.length,
      by: Object.fromEntries(NEEDS.map((n) => [n, turn.filter((r) => r.need === n).length])),
      new: rows.filter((r) => r.new).length + news,
      workspaces: byWorkspace(turn),
    },
  };
}

/** Every task on the board, past tasks.list's page. */
function everyTask(d: ModuleHost): Task[] {
  const found: Task[] = [];
  let page = d.tasks.list({ all: true, limit: 200 });
  for (;;) {
    found.push(...page.items);
    if (!page.more) return found;
    page = d.tasks.list({ all: true, limit: 200, before: page.items.at(-1)!.id });
  }
}

/** The ended requests the person has not opened, newest end first, and which of them are new: a request whose result is unseen once all
 * its work ended. Beside those the fake lists its newest finished tasks nobody decided on. */
function endedRequests(d: ModuleHost, tasks: Task[], { going, person }: { going: Set<number>; person: string }) {
  const closed = tasks.filter((t) => (t.state === 'done' || t.state === 'discarded') && !going.has(t.id));
  const multiplePeople = d.people.list().people.filter((p) => !p.removed && p.invited_until === null).length > 1;
  const visible = closed.filter((t) => !multiplePeople || t.requested_by === person);
  const unseen = new Set(d.requests.unseen(person).flatMap((r) => (visible.some((t) => t.id === r.task) ? [r.task] : [])));
  const seen = d.requests.seenTasks(person);
  const sample = visible.filter((t) => !t.decided && !seen.has(t.id) && !unseen.has(t.id)).slice(-3);
  const ended = [...visible.filter((t) => unseen.has(t.id)), ...sample]
    .map((t) => {
      // a request ends with the last of its work
      const last = closed.filter((x) => x.request === t.id).reduce((a, b) => ((b.done ?? '') > (a.done ?? '') ? b : a), t);
      return {
        task: t.id,
        title: t.title,
        state: t.state,
        at: last.done ?? last.created,
        by: last.to,
        line: last.evidence ?? '',
        unseen: true,
      };
    })
    .sort((a, b) => b.at.localeCompare(a.at));
  return { ended, unseen };
}

/** Marks exactly the ended rows shown to this person, optionally in the workspace of their last agent. */
export function markEndedRequestsSeen(d: ModuleHost, p: Record<string, unknown>, person: string): { task: number; at: string }[] {
  if (p.workspace !== undefined && (typeof p.workspace !== 'string' || !/^w[1-9]\d*$/.test(p.workspace)))
    throw invalidParams('workspace is a workspace key', 'workspace');
  const view = requestsView(d, {}, person) as { ended: { task: number; by: string; at: string }[] };
  const tasks = view.ended.filter((row) => {
    if (p.workspace === undefined) return true;
    return d.sessions.has(row.by) && identOf(row.by, hiredFrom(d.sessions, row.by)).workspace === p.workspace;
  });
  d.requests.markAllSeen(
    tasks.map((row) => row.task),
    person,
  );
  return tasks.map(({ task, at }) => ({ task, at }));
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

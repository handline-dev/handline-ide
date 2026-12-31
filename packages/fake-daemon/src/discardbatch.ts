// task.discard of a batch, as the daemon serves it: every task checked first, so all of them are discarded or none, each under its own
// reason (reasons, keyed "2" or "T2") or the shared one.
import { TaskFailure, type FakeTasks } from '#src/tasks.ts';

type Item = { task: unknown; reason: unknown };

type Caller = { agent: boolean; confirmed: boolean; own: (task: number) => unknown };
function caller(p: Record<string, unknown>, agent: boolean): Caller {
  const sent = p.confirm_request_work;
  if (sent !== undefined && typeof sent !== 'boolean') throw new TaskFailure('bad_request', 'confirm_request_work is a boolean');
  const reasons = (p.reasons ?? {}) as Record<string, unknown>;
  return { agent, confirmed: sent === true, own: (task) => reasons[String(task)] ?? reasons[`T${task}`] };
}

type Row = ReturnType<FakeTasks['find']>;

const open = (t: Row) => t.state !== 'done' && t.state !== 'discarded';

/** The open work serving a request, the deepest first. */
function workOf(tasks: FakeTasks, request: Row): Row[] {
  if (request.request !== request.id) return [];
  const all = tasks.all();
  const byId = new Map(all.map((t) => [t.id, t]));
  const depth = (t: Row): number => {
    const parent = t.parent ? byId.get(t.parent) : undefined;
    return parent ? 1 + depth(parent) : 0;
  };
  const work = all.filter((t) => t.request === request.id && t.id !== request.id && open(t));
  return work.sort((a, b) => depth(b) - depth(a));
}

// A discarded request takes the open work that serves it: a person says so with confirm_request_work, an agent never may.
function withRequestWork(tasks: FakeTasks, items: Item[], by: Caller): Item[] {
  const listed = new Map(items.map((e) => [tasks.find(e.task).id, e]));
  const expanded = new Map<number, Item>();
  for (const [id, item] of listed) {
    const work = workOf(tasks, tasks.find(id));
    if (work.length && (by.agent || !by.confirmed)) {
      const names = work.map((t) => `T${t.id}`).join(', ');
      const next = by.agent ? 'deal with it first' : 'confirm discarding the work too';
      throw new TaskFailure('refused', `request T${id} has open work (${names}) - ${next}`);
    }
    for (const t of work) expanded.set(t.id, listed.get(t.id) ?? { task: t.id, reason: by.own(t.id) ?? item.reason });
    expanded.set(id, item);
  }
  return [...expanded.values()];
}

export function discardOne(tasks: FakeTasks, p: Record<string, unknown>, agent: boolean): void {
  const t = tasks.find(p.task);
  if (t.state === 'done' || t.state === 'discarded') throw new TaskFailure('refused', `task ${t.id} is ${t.state}`);
  const items = withRequestWork(tasks, [{ task: t.id, reason: p.reason }], caller(p, agent));
  tasks.discardMany(items);
}

export function discardAll(tasks: FakeTasks, p: Record<string, unknown>, agent: boolean): void {
  if (!Array.isArray(p.tasks) || p.tasks.length === 0) throw new TaskFailure('bad_request', 'tasks is a list of task numbers');
  const by = caller(p, agent);
  const each = [...new Set(p.tasks)].map((task: unknown) => ({
    task,
    reason: by.own(Number(task)) ?? p.reason,
  }));
  for (const e of each) {
    const t = tasks.find(e.task);
    if (!String(e.reason ?? '').trim()) throw new TaskFailure('bad_request', `task ${t.id} needs a reason`);
    if (t.state === 'done' || t.state === 'discarded') throw new TaskFailure('refused', `task ${t.id} is ${t.state}`);
  }
  const items = withRequestWork(tasks, each, by);
  tasks.discardMany(items);
}

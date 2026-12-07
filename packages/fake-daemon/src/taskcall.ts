// The fake daemon's task methods: which ones it serves and how one call is answered by the store.
import { Failure, invalidParams, refused, storeFailure, unknownSetting } from '#src/errors.ts';
import { discardAll } from '#src/discardbatch.ts';
import { FOUNDER } from '#src/founder.ts';
import { timeOf } from '#src/history.ts';
import { changesOf } from '#src/taskchanges.ts';
import { prOf } from '#src/taskpr.ts';
import { REVIEW_LEVELS, REVIEW_WORKS, TaskFailure, type FakeTasks, type ReviewLevel, type ReviewWork } from '#src/tasks.ts';

type Call = { tasks: FakeTasks; p: Record<string, unknown>; person: string; agent: boolean };
/** Methods that change the store and answer with a fixed line. */
const PLAIN: Record<string, [said: string, run: (c: Call) => void]> = {
  'task.seen': ['Marked seen.', ({ tasks, p }) => tasks.seen(p)],
  'task.edit': ['Task changed.', ({ tasks, p, agent }) => tasks.edit(p, agent)],
  'task.withdraw': ['Task withdrawn.', ({ tasks, p }) => tasks.withdraw(p)],
  'task.plan_ask': ['Asked for a plan.', ({ tasks, p, person }) => tasks.askPlan(p, person)],
  'task.core_ask': ['Asked for the core logic.', ({ tasks, p, person }) => tasks.askCore(p, person)],
  'task.reopen': ['Task reopened.', ({ tasks, p }) => tasks.reopen(p)],
  'task.queue': ['Queued.', ({ tasks, p }) => tasks.move(p, ['draft'], 'queued')],
  'task.draft': ['Back to draft.', ({ tasks, p }) => tasks.move(p, ['queued', 'doing'], 'draft')],
  'task.release': ['Task released.', ({ tasks, p }) => tasks.release(p)],
  'task.merge': ['Tasks folded.', ({ tasks, p }) => tasks.merge(p)],
  'task.comment.edit': ['Comment changed.', ({ tasks, p, person, agent }) => tasks.comment({ p, op: 'edit', person, agent })],
  'task.comment.delete': ['Comment deleted.', ({ tasks, p, person }) => tasks.comment({ p, op: 'delete', person })],
  'task.turn.pop': ['Turn given back.', ({ tasks, p }) => tasks.turnPop(p)],
};

/** setting.set of an agent's review.<work> (null: a reset, back to every), checked as the daemon does. */
export function reviewSetting(tasks: FakeTasks, p: Record<string, unknown>): void {
  const work = String(p.key).slice('review.'.length);
  const level = p.reset === true ? 'every' : p.value;
  if (typeof p.agent !== 'string' || !p.agent) throw invalidParams("agent is an agent's key", 'agent');
  if (!REVIEW_WORKS.includes(work as ReviewWork)) throw unknownSetting(p.key);
  if (!REVIEW_LEVELS.includes(level as ReviewLevel))
    throw invalidParams(`${String(p.key)} is one of every, one_in_two, one_in_three, one_in_five, never`, 'value');
  if (work === 'contract' && level !== 'every')
    throw invalidParams('contract and data work is always looked at: its level stays every', 'value');
  tasks.setReview(p.agent, work as ReviewWork, level as ReviewLevel);
}

/** Answers one task method, turning the store's refusals into the daemon's errors. */
export function taskCall({
  tasks,
  method,
  p,
  person,
  agent,
  script,
}: {
  tasks: FakeTasks;
  method: string;
  p: Record<string, unknown>;
  person: string;
  agent: boolean;
  script: { accepted(said: string, extra?: Record<string, unknown>): unknown };
}): unknown {
  const ok = (said: string, extra?: Record<string, unknown>) => script.accepted(said, extra);
  tasks.by = person;
  const plain = Object.hasOwn(PLAIN, method) ? PLAIN[method] : undefined;
  try {
    if (plain) {
      plain[1]({ tasks, p, person, agent });
      return ok(plain[0]);
    }
    switch (method) {
      case 'task.history':
        return tasks.history(p);
      case 'task.time':
        return timeOf(p.task, tasks);
      case 'task.changes':
        return changesOf(p, tasks);
      case 'task.pr':
        return prOf(p, tasks);
      case 'tasks.list': {
        const list = tasks.list(p);
        // The texts a turn's ask replaced are in task.get only.
        const lean = list.items.map((t) => ({ ...t, turns: t.turns?.map(({ earlier: _, ...x }) => x) }));
        return { ...list, items: agent ? lean.map((t) => ({ ...t, unread: 0, first_unread: null })) : lean };
      }
      case 'task.get': {
        const t = tasks.get(p, { agent });
        return agent ? { ...t, unread: 0, first_unread: null } : t;
      }
      case 'lessons.list':
        // human is the founder, whose preferences are kept under their key (p1, as names.list has it)
        return tasks.lessonsOf(p.agent === 'human' ? 'p1' : typeof p.agent === 'string' && p.agent ? p.agent : person);
      case 'lesson.remove':
        if (!Number.isInteger(p.id)) throw invalidParams('id is a lesson number', 'id');
        if (!tasks.removeLesson(Number(p.id))) throw new Failure('not_found', `no lesson ${String(p.id)}`, { what: 'lesson' });
        return ok(`Lesson ${String(p.id)} removed`);
      case 'access.list':
        if (typeof p.agent !== 'string' || !p.agent) throw invalidParams("agent is an agent's key", 'agent');
        return { grants: [], rules: tasks.allowRules.get(p.agent) ?? [] };
      case 'access.rule_remove': {
        if (typeof p.agent !== 'string' || typeof p.rule !== 'string') throw invalidParams('agent and rule are strings', 'rule');
        const left = (tasks.allowRules.get(p.agent) ?? []).filter((r) => r.rule !== p.rule);
        tasks.allowRules.set(p.agent, left);
        return ok(`No longer always allowed: ${p.rule}`);
      }
      case 'agent.review':
        if (typeof p.agent !== 'string' || !p.agent) throw invalidParams("agent is an agent's key", 'agent');
        return tasks.reviewOf(p.agent);
      case 'warning.dismiss':
        if (typeof p.id !== 'string' || !p.id) throw invalidParams("id is a warning's id (a machine item's id)", 'id');
        if (!tasks.dismissWarning(p.id)) throw new Failure('not_found', `no warning ${p.id}`, { what: 'warning', name: p.id });
        return ok('Warning dismissed.');
      case 'task.comment.recipients':
        return tasks.recipients(p, person);
      case 'task.new':
        return ok('Task asked.', { task: tasks.create(p, person, agent) });
      case 'task.plan':
        return ok('The plan is kept.', { version: tasks.writePlan(p, person) });
      case 'task.plan_ok':
        tasks.markPlan(p, person);
        return ok(p.ok === false ? 'The plan is no longer OK.' : 'The plan is OK.');
      case 'task.ok':
        // An agent records the founder's OK only from their comment, which the fake does not serve.
        if (agent)
          throw new TaskFailure('refused', "Approve is the founder's: an agent records it only from their comment (--comment <id>)");
        return ok(tasks.ok(p));
      case 'task.redo': {
        const { said, comment } = tasks.redo(p, person);
        return ok(said, { comment });
      }
      case 'task.done':
        return ok(tasks.done(p));
      case 'task.discard':
        if (Array.isArray(p.tasks)) discardAll(tasks, p);
        else tasks.discard(p);
        return ok('Task discarded.');
      case 'task.comment.add':
        if (typeof p.done === 'string' && p.done.trim() && (p.turn === undefined || p.turn === 'human'))
          throw invalidParams('done goes with a turn to an agent: a review whose pass closes the task', 'done');
        if (typeof p.owner === 'string' && p.owner) {
          const given = (k: string) => String(p[k] ?? '').trim() !== '';
          if (given('turn') || given('done') || given('later')) throw invalidParams('owner goes with no turn, done or later', 'owner');
          const t = tasks.find(p.task);
          if (!agent && t.review?.ready && t.turns?.at(-1)?.agent === FOUNDER) {
            const { said, comment } = tasks.redo({ task: p.task, note: p.text, to: p.owner }, person); // giving it on sends it back
            return ok(said, { comment });
          }
          tasks.edit({ task: p.task, owner: p.owner }, agent);
        }
        return ok('Comment added.', { comment: tasks.comment({ p, op: 'add', person, agent }) });
      default:
        throw refused({ gate: 'unsupported', reason: `the fake daemon does not serve ${method}` });
    }
  } catch (e) {
    if (!(e instanceof TaskFailure)) throw e;
    throw storeFailure(e);
  }
}

// The fake daemon's task methods: which ones it serves and how one call is answered by the store.
import { Failure, invalidParams, refused, storeFailure } from '#src/errors.ts';
import { discardAll } from '#src/discardbatch.ts';
import { timeOf } from '#src/history.ts';
import { changesOf } from '#src/taskchanges.ts';
import { prOf } from '#src/taskpr.ts';
import { REVIEW_LEVELS, REVIEW_WORKS, TaskFailure, type FakeTasks, type ReviewLevel, type ReviewWork } from '#src/tasks.ts';

/** Answers one task method, turning the store's refusals into the daemon's errors. */
export function taskCall(
  tasks: FakeTasks,
  method: string,
  p: Record<string, unknown>,
  person: string,
  agent: boolean,
  script: { accepted(said: string, extra?: Record<string, unknown>): unknown },
): unknown {
  const ok = (said: string, extra?: Record<string, unknown>) => script.accepted(said, extra);
  tasks.by = person;
  try {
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
      case 'task.seen':
        return (tasks.seen(p), ok('Marked seen.'));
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
      case 'agent.review_set':
        if (typeof p.agent !== 'string' || !p.agent) throw invalidParams("agent is an agent's key", 'agent');
        if (!REVIEW_WORKS.includes(p.work as ReviewWork)) throw invalidParams('work is contract, screen, daemon or docs', 'work');
        if (!REVIEW_LEVELS.includes(p.level as ReviewLevel))
          throw invalidParams('level is every, one_in_two, one_in_three, one_in_five or never', 'level');
        if (p.work === 'contract' && p.level !== 'every')
          throw refused('state', 'contract and data work is always looked at: its level stays every');
        return (tasks.setReview(p.agent, p.work as ReviewWork, p.level as ReviewLevel), ok('Review level set.'));
      case 'warning.dismiss':
        if (typeof p.id !== 'string' || !p.id) throw invalidParams("id is a warning's id (a machine item's id)", 'id');
        if (!tasks.dismissWarning(p.id)) throw new Failure('not_found', `no warning ${p.id}`, { what: 'warning', name: p.id });
        return ok('Warning dismissed.');
      case 'task.comment.recipients':
        return tasks.recipients(p, person);
      case 'task.new':
        return ok('Task asked.', { task: tasks.create(p, person, agent) });
      case 'task.edit':
        return (tasks.edit(p, agent), ok('Task changed.'));
      case 'task.withdraw':
        return (tasks.withdraw(p), ok('Task withdrawn.'));
      case 'task.plan':
        return ok('The plan is kept.', { version: tasks.writePlan(p, person) });
      case 'task.plan_ok':
        return (tasks.markPlan(p, person), ok(p.ok === false ? 'The plan is no longer OK.' : 'The plan is OK.'));
      case 'task.plan_ask':
        return (tasks.askPlan(p, person), ok('Asked for a plan.'));
      case 'task.core_ask':
        return (tasks.askCore(p, person), ok('Asked for the core logic.'));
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
      case 'task.reopen':
        return (tasks.reopen(p), ok('Task reopened.'));
      case 'task.queue':
        return (tasks.move(p, ['draft'], 'queued'), ok('Queued.'));
      case 'task.draft':
        return (tasks.move(p, ['queued', 'doing'], 'draft'), ok('Back to draft.'));
      case 'task.discard':
        return (Array.isArray(p.tasks) ? discardAll(tasks, p) : tasks.discard(p), ok('Task discarded.'));
      case 'task.release':
        return (tasks.release(p), ok('Task released.'));
      case 'task.merge':
        return (tasks.merge(p), ok('Tasks folded.'));
      case 'task.comment.add':
        if (typeof p.done === 'string' && p.done.trim() && (p.turn === undefined || p.turn === 'human'))
          throw invalidParams('done goes with a turn to an agent: a review whose pass closes the task', 'done');
        return ok('Comment added.', { comment: tasks.comment(p, 'add', person, { agent }) });
      case 'task.comment.edit':
        return (tasks.comment(p, 'edit', person, { agent }), ok('Comment changed.'));
      case 'task.comment.delete':
        return (tasks.comment(p, 'delete', person), ok('Comment deleted.'));
      case 'task.turn.pop':
        return (tasks.turnPop(p), ok('Turn given back.'));
      default:
        throw refused('unsupported', `the fake daemon does not serve ${method}`);
    }
  } catch (e) {
    if (!(e instanceof TaskFailure)) throw e;
    throw storeFailure(e);
  }
}

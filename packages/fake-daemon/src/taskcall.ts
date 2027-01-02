// The fake daemon's task methods: which ones it serves and how one call is answered by the store.
import { Failure, invalidParams, refused, storeFailure } from '#src/errors.ts';
import { discardAll, discardOne } from '#src/discardbatch.ts';
import { FOUNDER } from '#src/founder.ts';
import { timeOf } from '#src/history.ts';
import { changesOf, fileOf } from '#src/taskchanges.ts';
import { prOf } from '#src/taskpr.ts';
import { turnFrom } from '#src/turnfrom.ts';
import { TaskFailure, type FakeTasks } from '#src/tasks.ts';

type Call = { tasks: FakeTasks; p: Record<string, unknown>; person: string; identity: string; viewer: string; agent: boolean };
function approved({ tasks, p, identity, person }: Call): string {
  const said = tasks.ok(p, FOUNDER);
  const row = tasks.find(p.task);
  const comment = row.comments?.at(-1);
  if (typeof p.note === 'string' && p.note.trim() && comment)
    tasks.commentWriters.set(`${row.id}:${comment.id}`, { identity, name: person });
  return said;
}
/** Methods that change the store and answer with a fixed line. */
const PLAIN: Record<string, [said: string, run: (c: Call) => void]> = {
  'task.seen': ['Marked seen.', ({ tasks, p, viewer }) => tasks.seen(p, viewer)],
  'task.edit': [
    'Task changed.',
    ({ tasks, p, agent, identity }) => {
      const row = tasks.find(p.task);
      const writer = tasks.briefWriters.get(row.id) ?? tasks.seedWriter(row.from);
      if (p.body !== undefined) tasks.checkWords(writer, identity);
      tasks.edit(p, agent);
    },
  ],
  'task.reopen': ['Task reopened.', ({ tasks, p }) => tasks.reopen(p)],
  'task.queue': ['Queued.', ({ tasks, p }) => tasks.move(p, ['draft'], 'queued')],
  'task.draft': ['Back to draft.', ({ tasks, p }) => tasks.move(p, ['queued', 'doing'], 'draft')],
  'task.release': ['Task released.', ({ tasks, p }) => tasks.release(p)],
  'task.merge': ['Tasks folded.', ({ tasks, p }) => tasks.merge(p)],
  'task.comment.edit': [
    'Comment changed.',
    ({ tasks, p, person, identity, agent }) => {
      const row = tasks.find(p.task);
      const author = row.comments?.find((comment) => comment.id === p.comment)?.author;
      const writer = tasks.commentWriters.get(`${row.id}:${String(p.comment)}`) ?? tasks.seedWriter(author);
      tasks.checkWords(writer, identity);
      tasks.comment({ p, op: 'edit', person, agent });
    },
  ],
  'task.comment.delete': ['Comment deleted.', ({ tasks, p, person }) => tasks.comment({ p, op: 'delete', person })],
  'task.turn.pop': [
    'Turn given back.',
    ({ tasks, p, agent }) => (agent && tasks.find(p.task).review?.ready ? tasks.takeBack(p.task, String(p.note ?? '')) : tasks.turnPop(p)),
  ],
};

type TaskCall = {
  tasks: FakeTasks;
  method: string;
  p: Record<string, unknown>;
  person: string;
  identity: string;
  viewer: string;
  agent: boolean;
  script: { accepted(said: string, extra?: Record<string, unknown>): unknown };
  /** The node id of the machine the caller gives work from; refuses a caller whose machine runs no work. */
  callerNode?: () => string;
  /** task.move's answer. */
  move?: () => { action: unknown };
  places?: () => unknown;
  /** task.move_now and task.move_cancel. */
  control?: () => void;
};

function listTasks(tasks: FakeTasks, p: Record<string, unknown>, agent: boolean) {
  const list = tasks.list(p);
  // The texts a turn's ask replaced are in task.get only.
  const lean = list.items.map((t) => ({ ...t, turns: t.turns?.map(({ earlier: _, ...x }) => x) }));
  return { ...list, items: agent ? lean.map((t) => ({ ...t, unread: 0, first_unread: null })) : lean };
}

function accessList(tasks: FakeTasks, p: Record<string, unknown>) {
  if (typeof p.agent !== 'string' || !p.agent) throw invalidParams("agent is an agent's key", 'agent');
  if (!tasks.isAgent(p.agent)) throw new Failure('not_found', `no agent ${p.agent}`, { what: 'agent' });
  return { rules: tasks.allowRules.get(p.agent) ?? [] };
}

function getTask(tasks: FakeTasks, p: Record<string, unknown>, agent: boolean) {
  const task = tasks.get(p, { agent });
  return agent ? { ...task, unread: 0, first_unread: null } : task;
}

/** Answers one task method, turning the store's refusals into the daemon's errors. */
export function taskCall({
  tasks,
  method,
  p,
  person,
  identity,
  viewer,
  agent,
  script,
  callerNode,
  move,
  places,
  control,
}: TaskCall): unknown {
  const ok = (said: string, extra?: Record<string, unknown>) => script.accepted(said, extra);
  tasks.by = person;
  const plain = Object.hasOwn(PLAIN, method) ? PLAIN[method] : undefined;
  try {
    if (plain) {
      plain[1]({ tasks, p, person, identity, viewer, agent });
      return ok(plain[0]);
    }
    switch (method) {
      case 'task.history':
        return tasks.history(p);
      case 'task.time':
        return timeOf(p.task, tasks);
      case 'task.changes':
        return changesOf(p, tasks);
      case 'task.file':
        return fileOf(p, tasks);
      case 'task.pr':
        return prOf(p, tasks);
      case 'tasks.list':
        return listTasks(tasks, p, agent);
      case 'task.get':
        return getTask(tasks, p, agent);
      case 'settled.get':
        return { settled: false, settled_since: null }; // an agent is always busy in the fake, so a held notice waits for its slot
      case 'lessons.list':
        return tasks.lessonsOf(typeof p.agent === 'string' && p.agent ? p.agent : person, p.owner_rules === true);
      case 'lesson.remove':
        if (!Number.isInteger(p.id)) throw invalidParams('id is a lesson number', 'id');
        if (!tasks.removeLesson(Number(p.id))) throw new Failure('not_found', `no lesson ${String(p.id)}`, { what: 'lesson' });
        return ok(`Lesson ${String(p.id)} removed`);
      case 'access.list':
        return accessList(tasks, p);
      case 'access.rule_remove': {
        if (typeof p.agent !== 'string' || typeof p.rule !== 'string') throw invalidParams('agent and rule are strings', 'rule');
        const left = (tasks.allowRules.get(p.agent) ?? []).filter((r) => r.rule !== p.rule);
        tasks.allowRules.set(p.agent, left);
        return ok(`No longer always allowed: ${p.rule}`);
      }
      case 'warning.dismiss':
        if (typeof p.id !== 'string' || !p.id) throw invalidParams("id is a warning's id (a machine item's id)", 'id');
        if (!tasks.dismissWarning(p.id, viewer)) throw new Failure('not_found', `no warning ${p.id}`, { what: 'warning', name: p.id });
        return ok('Warning dismissed.');
      case 'task.comment.recipients':
        return tasks.recipients(p, person);
      case 'task.move':
        return ok('The move has begun.', move?.());
      case 'task.places':
        return places?.();
      case 'task.move_now':
      case 'task.move_cancel':
        control?.();
        return ok(method === 'task.move_now' ? 'Moving now.' : 'Cancelled.');
      case 'task.new': {
        if (p.this_device !== undefined && typeof p.this_device !== 'boolean')
          throw invalidParams('this_device is true or false', 'this_device');
        const node = p.this_device === true && callerNode ? callerNode() : null;
        const task = tasks.create(p, person, { agent, identity });
        if (!agent) {
          tasks.briefWriters.set(task, { identity, name: person });
        }
        if (node !== null) tasks.place(task, node);
        return ok('Task asked.', { task });
      }
      case 'task.ok':
        // An agent records the founder's OK only from their comment, which the fake does not serve.
        if (agent)
          throw new TaskFailure('refused', "Approve is the founder's: an agent records it only from their comment (--comment <id>)");
        return ok(approved({ tasks, p, identity, person, viewer, agent }));
      case 'task.redo': {
        const { said, comment } = tasks.redo(p, person);
        if (!agent) tasks.commentWriters.set(`${String(p.task)}:${comment}`, { identity, name: person });
        return ok(said, { comment });
      }
      case 'task.done':
        return ok(tasks.done(p, { agent, person }));
      case 'task.discard':
        if (Array.isArray(p.tasks)) discardAll(tasks, p, agent);
        else discardOne(tasks, p, agent);
        return ok('Task discarded.');
      case 'task.comment.add': {
        if (typeof p.done === 'string' && p.done.trim() && (p.turn === undefined || p.turn === 'human'))
          throw invalidParams('done goes with a turn to an agent: a review whose pass closes the task', 'done');
        const from = turnFrom(p, tasks.now());
        if (typeof p.owner === 'string' && p.owner) {
          const given = (k: string) => String(p[k] ?? '').trim() !== '';
          if (given('turn') || given('done') || given('later')) throw invalidParams('owner goes with no turn, done or later', 'owner');
          const t = tasks.find(p.task);
          if (!agent && t.review?.ready && t.turns?.at(-1)?.agent === FOUNDER) {
            const { said, comment } = tasks.redo({ task: p.task, note: p.text, to: p.owner }, person); // giving it on sends it back
            tasks.commentWriters.set(`${String(p.task)}:${comment}`, { identity, name: person });
            return ok(said, { comment });
          }
          tasks.edit({ task: p.task, owner: p.owner }, agent);
        }
        const comment = tasks.comment({ p, op: 'add', person, agent, from });
        if (!agent) tasks.commentWriters.set(`${String(p.task)}:${comment}`, { identity, name: person });
        return ok('Comment added.', { comment });
      }
      default:
        throw refused({ gate: 'unsupported', reason: `the fake daemon does not serve ${method}` });
    }
  } catch (e) {
    if (!(e instanceof TaskFailure)) throw e;
    throw storeFailure(e);
  }
}

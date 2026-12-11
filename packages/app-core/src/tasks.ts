// What a task looks like right after the person's verb, before the daemon has answered: the pure half of an optimistic task write.
import type { Task } from '@handline/client';

export type TaskVerb = 'done' | 'discard' | 'queue' | 'draft' | 'edit' | 'reopen' | 'release' | 'withdraw';
export interface TaskEdit {
  owner?: string;
  title?: string;
  time_box?: string;
  priority?: 1 | 2 | 3;
}

/** The task as the verb leaves it, or undefined when the transition is not one this knows for certain (a verb the daemon decides, such as
 * reopen or release). Then the write shows a pending mark and changes nothing. */
export function taskAfter({ verb, task, now, edit = {} }: { verb: TaskVerb; task: Task; now: string; edit?: TaskEdit }): Task | undefined {
  switch (verb) {
    case 'done':
      return task.state === 'doing' || task.state === 'queued' ? { ...task, state: 'done', done: now } : undefined;
    case 'discard':
      return task.state === 'done' || task.state === 'discarded' ? undefined : { ...task, state: 'discarded' };
    case 'queue':
      return task.state === 'draft' ? { ...task, state: 'queued' } : undefined;
    case 'draft':
      return task.state === 'queued' ? { ...task, state: 'draft' } : undefined;
    case 'edit':
      return {
        ...task,
        ...(edit.owner ? { to: edit.owner } : {}),
        ...(edit.title ? { title: edit.title } : {}),
        ...(edit.time_box ? { time_box: edit.time_box } : {}),
        ...(edit.priority ? { priority: edit.priority } : {}),
      };
    default:
      return undefined; // reopen, release and withdraw: where the daemon puts the task depends on more than this knows
  }
}

/** How a task is named wherever it is shown: T<id>. A message is #<id>; a task is never written with #. */
export const taskRef = (id: number): string => `T${id}`;

/** What a person typed as a new task: its first line the title, cut to the 80 the daemon keeps, and the rest the body. */
export function taskText(text: string): { title: string; body: string } {
  const [title = '', ...rest] = text.trim().split('\n');
  return { title: title.trim().slice(0, 80), body: rest.join('\n').trim() };
}

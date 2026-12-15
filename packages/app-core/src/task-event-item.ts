// A task change the agent made, as chat.page lists it (an item of kind task_event), drawn as a row of its task's card.
import type { TranscriptItem } from '@handline/client';
import type { TaskEvent } from '#src/chat-runs.ts';

type Field = NonNullable<NonNullable<TranscriptItem['task_event']>['fields']>[number];

/** The row for a change of `item`'s task: what kind of change, and the line under the task's title. Null for an unblock, which is the
 * start of the task's work (unblockedStart), and for an item that is no task change. */
export function taskEventOf(item: TranscriptItem, nameOf: (key: string) => string): TaskEvent | null {
  const ev = item.task_event;
  if (!ev || ev.event === 'unblocked') return null;
  const base = { key: `e${item.id}`, at: item.at, id: `T${ev.task}`, title: ev.title ?? '', line: `item:${item.id}` };
  if (ev.event === 'opened')
    return {
      ...base,
      kind: 'add',
      detail: ev.assignee ? `Opened and assigned to ${nameOf(ev.assignee)}` : 'Opened',
    };
  if (ev.event === 'done') return { ...base, kind: 'done', detail: 'Done', after: 'done' };
  if (ev.event === 'withdrawn') return { ...base, kind: 'discard', detail: 'Discarded' };
  const fields = ev.fields ?? [];
  const who = fields.find((f) => f.field === 'assignee');
  if (who?.now)
    return {
      ...base,
      kind: 'handoff',
      detail: `Handed to ${nameOf(who.now)}`,
      before: who.was || 'nobody',
      after: who.now,
    };
  const f = fields[0];
  return f ? { ...base, ...edited(f) } : { ...base, kind: 'edit', detail: ev.change ?? 'Changed' };
}

function edited(f: Field): Pick<TaskEvent, 'kind' | 'detail' | 'before' | 'after'> {
  if (f.field === 'state' && f.now === 'done') return { kind: 'done', detail: 'Done', after: 'done' };
  if (f.field === 'state' && f.now === 'discarded') return { kind: 'discard', detail: 'Discarded' };
  if (f.field === 'blocked_by') return { kind: 'edit', detail: f.now ? `Waits on ${f.now}` : `No longer waits on ${f.was ?? ''}` };
  if (f.field === 'body') return { kind: 'edit', detail: 'Brief edited' };
  if (f.field === 'state') return { kind: 'edit', detail: `Moved to ${f.now}` };
  return {
    kind: 'edit',
    detail: f.field === 'title' ? 'Renamed' : `Changed ${f.field}`,
    before: f.was || '—',
    after: f.now || '—',
  };
}

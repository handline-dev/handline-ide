import { describe, expect, it } from 'vitest';
import type { Task } from '@handline/client';
import { countsOf, openRows } from '#src/requests/openRequestRows.ts';

const task = (id: number, over: Partial<Task> = {}) =>
  ({ id, state: 'doing', title: `t${id}`, to: 'architect', ...over }) as unknown as Task;
const rows = (open: Task[], turn: number[] = []) => openRows({ open, turn: new Set(turn), me: 'you' });

describe('the open requests list', () => {
  it('orders paused, waiting, in progress from the top', () => {
    const got = rows([
      task(1),
      task(2, { state: 'queued', hold_reason: 'paused' }),
      task(3, { state: 'queued', waiting: { on: 'tasks', tasks: [9] } as never }),
    ]);
    expect(got.map((r) => [r.task.id, r.group])).toEqual([
      [2, 'hold'],
      [3, 'waiting'],
      [1, 'doing'],
    ]);
  });
  it('leaves out what is on Your turn and drafts', () => {
    expect(rows([task(1), task(2, { state: 'draft' })], [1])).toEqual([]);
  });
  it('counts what is open', () => {
    const got = rows([task(1), task(2), task(3, { state: 'queued', waiting: { on: 'tasks', tasks: [9] } as never })]);
    expect(countsOf(got)).toEqual({ total: 3, doing: 2, waiting: 1 });
  });
});

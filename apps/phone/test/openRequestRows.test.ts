import { describe, expect, it } from 'vitest';
import type { Task } from '@handline/client';
import { openRows } from '#src/requests/openRequestRows.ts';

const now = Date.parse('2026-12-27T12:00:00Z');
const task = (id: number, over: Partial<Task> = {}) =>
  ({ id, state: 'doing', title: `t${id}`, to: 'architect', created: '2026-12-27T00:00:00Z', ...over }) as unknown as Task;
const rows = (open: Task[], turn: number[] = []) => openRows({ open, turn: new Set(turn), me: 'you', now });

describe('the open requests list', () => {
  it('orders on hold, waiting, in progress from the top, as the Mac app does', () => {
    const got = rows([
      task(1),
      task(2, { state: 'queued', created: '2026-12-01T00:00:00Z' }),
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
});

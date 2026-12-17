import type { PendingRequest } from '@handline/client';
import { expect, it } from 'vitest';
import { laterNext, taskLater } from '#src/requests/taskLater.ts';

const iso = (...d: [number, number, number, number]) => new Date(...d).toISOString();

it("a task's Later takes its own rows, not its warning's, and is put off only when none of them waits", () => {
  const row = (source: string, id: string, task: number) => ({ source, id, task }) as PendingRequest;
  const at = { until: iso(2026, 11, 20, 9) };
  const off = { p: row('task', '7', 7), at };
  expect(taskLater(7, [row('machine', 'm', 7), row('task', '8', 8)], [off])).toEqual({ keys: ['task:7'], at });
  expect(taskLater(7, [row('comment', '3', 7)], [off])).toEqual({ keys: ['comment:3', 'task:7'], at: null });
  expect(taskLater(7, [], [])).toEqual({ keys: [], at: null });
});

it('the next return is the soonest time, and none when all wait for tasks', () => {
  const soon = { until: iso(2026, 11, 20, 9) };
  expect(laterNext([{ after_task: 9 }, { until: iso(2026, 11, 24, 9) }, soon])).toBe(soon);
  expect(laterNext([{ after_task: 9 }])).toBeUndefined();
});

import { QueryClient } from '@tanstack/react-query';
import { expect, test } from 'vitest';
import { placeWrites } from '#src/place-writes.ts';
import { qk } from '#src/reads.ts';

test("a move's answer begins it on the task, and never undoes an end that came first", () => {
  const qc = new QueryClient();
  const key = qk.task('d1', 7);
  const action = { id: 3, state: 'running', stage: 'draining' };
  const answered = (last_action?: object) => {
    qc.setQueryData(key, { id: 7, last_action });
    placeWrites['task.move'].reconcile?.({ qc, d: 'd1' } as never, { task: 7 } as never, { action } as never);
    return qc.getQueryData<{ last_action: object }>(key)?.last_action;
  };
  expect(answered({ id: 2, state: 'failed' })).toEqual(action);
  expect(answered({ id: 3, state: 'done' })).toEqual({ id: 3, state: 'done' });
});

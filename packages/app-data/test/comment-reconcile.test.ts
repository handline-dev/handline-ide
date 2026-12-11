import { QueryClient } from '@tanstack/react-query';
import { describe, expect, it } from 'vitest';
import { writes } from '#src/writes.ts';
import { qk } from '#src/reads.ts';

const D = 'd1';
const run = (result: object) => {
  const qc = new QueryClient();
  const c = { qc, d: D, me: 'me', author: 'me', now: 't', row: -1 };
  qc.setQueryData(qk.task(D, 7), { id: 7, comments: [{ id: 1, task: 7, author: 'me', at: 't', text: 'old' }] });
  const w = writes['task.comment.add'];
  w.patch?.(c, { task: 7, text: 'new' } as never);
  w.reconcile?.(c, { task: 7, text: 'new' } as never, result as never);
  return (qc.getQueryData(qk.task(D, 7)) as { comments: { id: number }[] }).comments.map((m) => m.id);
};

describe('a comment added', () => {
  it('takes the id the daemon gave it', () => {
    expect(run({ comment: 5 })).toEqual([1, 5]);
  });
  it('is dropped when no comment was written (a temp’s words went to its agent)', () => {
    expect(run({})).toEqual([1]);
  });
});

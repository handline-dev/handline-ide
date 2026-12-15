import { expect, test } from 'vitest';
import { QueryClient } from '@tanstack/react-query';
import { IDS_PER_READ, cachedBatches, idBatches } from '#src/tasks-by-id.ts';
import { keyOf } from '#src/reads.ts';

const upTo = (from: number, n: number) => Array.from({ length: n }, (_, i) => from + i);

test('numbers asked before keep their read; later ones are read alone, never over the most a read takes', () => {
  const first = idBatches([], [3, 1, 3]);
  expect(first).toEqual([[3, 1]]);
  expect(idBatches(first, [1, 3])).toBe(first);
  const more = idBatches(first, [1, 2, 3, ...upTo(1000, IDS_PER_READ + 4)]);
  expect(more[0]).toBe(first[0]);
  expect(more.map((b) => b.length)).toEqual([2, IDS_PER_READ, 5]);
});

test('a chat opened again starts from the answered reads of its tasks, so only what is missing is read', () => {
  const qc = new QueryClient();
  const keep = (params: object) => qc.setQueryData(keyOf('d1', 'tasks.list', params), { items: [] });
  keep({ ids: [1, 2] });
  keep({ ids: [9] });
  keep({ ids: [50] });
  keep({ state: 'open' });
  const asked = cachedBatches(qc, 'd1', [1, 2, 3, 9]);
  expect(asked).toEqual([[1, 2], [9]]);
  expect(idBatches(asked, [1, 2, 3, 9]).at(-1)).toEqual([3]);
});

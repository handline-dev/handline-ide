// A page of a task's committed file (task.file): read once when asked for, never kept as a cache entry.
import { useCallback } from 'react';
import { useStore } from '@handline/app-react';

/** Which committed file a diff reads its lines from. */
export type TaskFileSource = { task: number; repo: string; commit: string; path: string };

/** Reads lines `from`..`to` of a task's committed file; `lines` are those lines, `total` how long the file is. */
export function useTaskFile(): (source: TaskFileSource, from: number, to: number) => Promise<{ lines: string[]; total: number }> {
  const { client } = useStore();
  return useCallback(
    async (source, from, to) => {
      const r = await client.call('task.file', { ...source, from, to });
      return { lines: r.lines, total: r.total };
    },
    [client],
  );
}

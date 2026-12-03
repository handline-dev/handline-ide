// What opening a task marks as read (task.seen): the newest comment, and again when a newer one arrives while the page is open.
import { useEffect, useRef } from 'react';
import { useTask } from '#src/read.ts';
import { useWrite } from '#src/write.ts';

const ENDED = new Set(['done', 'discarded']);

/** Whether opening sends task.seen: for a newer comment, or once for an ended task, whose result is marked seen only by task.seen. */
export function seenMark(s: { unread: number; ended: boolean; newest: number; told: number }): 'mark' | 'skip' | 'none' {
  if (s.told > 0 && s.newest <= s.told) return 'none';
  if (s.unread === 0 && s.told === 0 && !s.ended) return 'skip';
  return 'mark';
}

/** Marks the task's comments as seen once it has loaded and `active`, and again for each newer comment; never twice for one number. */
export function useTaskSeen(task: number, active = true): void {
  const mark = useWrite('task.seen', String(task));
  const t = useTask(task).data;
  const newest = t ? Math.max(0, ...t.comments.map((m) => m.id)) : 0;
  const told = useRef(0);
  useEffect(() => {
    told.current = 0;
  }, [task]);
  useEffect(() => {
    if (!active || !t || t.unread === undefined) return;
    const what = seenMark({ unread: t.unread, ended: ENDED.has(t.state), newest, told: told.current });
    if (what === 'none') return;
    told.current = Math.max(newest, 1);
    if (what === 'mark') mark.mutate({ task, upto: newest });
  }, [active, t, newest, task]); // eslint-disable-line react-hooks/exhaustive-deps
}

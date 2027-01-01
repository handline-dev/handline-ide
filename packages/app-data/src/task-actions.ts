// Give back on a task, shared by the web and phone screens.
import { changeTurn } from '@handline/app-core/tasks';
import type { Task } from '@handline/client';
import { useWrite, type WriteOptions } from '#src/write.ts';

/** Give back: the founder passes their top turn to the turn below; a second press while one is on its way sends nothing. */
export function useGiveBack() {
  const w = useWrite('task.turn.pop');
  const give = (task: number) => {
    if (!w.isPending) w.mutate({ task, outcome: 'pass' });
  };
  /** The same, for a window that waits for the answer. */
  const giveAsync = async (task: number) => {
    if (!w.isPending) await w.mutateAsync({ task, outcome: 'pass' });
  };
  return { give, giveAsync, pending: w.isPending, error: w.error };
}

/** Ask a draft's opener to change it: the founder's note with the opener's turn on top; the draft stays a draft and leaves the next Run. */
export function useAskChange(opts: WriteOptions = {}) {
  const w = useWrite('task.comment.add', undefined, opts);
  return {
    pending: w.isPending,
    ask: (draft: Pick<Task, 'id' | 'from' | 'to'>, note: string) => {
      const turn = changeTurn(draft);
      return w.mutateAsync({ task: draft.id, text: note, ...(turn ? { turn } : {}) });
    },
  };
}

// Give back on a task, shared by the web and phone screens.
import { useWrite } from '#src/write.ts';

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

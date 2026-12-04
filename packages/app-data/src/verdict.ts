import { useQueryClient } from '@tanstack/react-query';
import type { TaskDetail } from '@handline/client';
import { useData } from '#src/provider.ts';
import { qk } from '#src/reads.ts';
import { useWrite } from '#src/write.ts';

/** The founder's answers to a Ready task, each settled once the task is read again, and the task's review as the cache has it (undefined: not read): usable
 * after the screen that asked is gone. */
export function useVerdict(task: number) {
  const qc = useQueryClient();
  const { daemon } = useData();
  const { mutateAsync: ok } = useWrite('task.ok');
  const { mutateAsync: redo } = useWrite('task.redo');
  const queryKey = qk.task(daemon, task);
  const refresh = () => qc.refetchQueries({ queryKey, type: 'all' }, { throwOnError: true });
  // The Requests rows too: a held verdict hides its row only until this settles, so a stale read would show it again.
  const again = () =>
    Promise.all([
      refresh(),
      ...(['requests.view', 'requests.pending'] as const).map((r) => qc.refetchQueries({ queryKey: qk.resource(daemon, r) })),
    ]).catch(() => {});
  return {
    daemon,
    refresh,
    review: () => qc.getQueryData<TaskDetail>(queryKey)?.review,
    // `ready`: the comment of the Ready it was pressed on. A refusal (a newer result came) reads the task again too.
    ok: (ready: number) => ok({ task, ready }).finally(again),
    redo: (ready: number, note: string) => redo({ task, ready, note }).finally(again),
  };
}

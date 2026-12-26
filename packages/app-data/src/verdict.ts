import { useMutation, useMutationState, useQueryClient } from '@tanstack/react-query';
import { useData } from '#src/data-context.ts';
import { qk } from '#src/reads.ts';
import { noteSettled, settledOf, useSettled } from '#src/settled.ts';
import { useWrite } from '#src/write.ts';

/** The key a task's settled verdict is kept under. */
export const settledKey = (daemon: string, task: number) => `${daemon}:task:${task}`;

/** An answer to a Ready as it is pressed. */
export interface Verdict {
  ok: boolean;
  /** The comment of the Ready it answers: the daemon refuses it once a newer result has replaced that one. */
  ready: number;
  /** The words that go with it, as they show while it is on its way; an Approve's may be empty. */
  said: string;
}
/** A verdict on its way: pressed, not yet in the task as read. */
export interface PendingVerdict {
  ok: boolean;
  said: string;
  at: string;
}
type Pressed = Verdict & {
  /** Settles when it is to be sent (true) or was taken back (false). */
  confirm: () => Promise<boolean>;
  /** The note as it is when it goes, in place of `said`. */
  note?: () => string;
  /** Pictures sent with a Send back: attachment ids of the caller's uploads. */
  images?: readonly string[];
};

const verdictKey = (daemon: string) => ['verdict', daemon] as const;

/** The founder's answer to a Ready task, as one mutation: pending from the press, through the time it can be taken back, until the
 * task is read again with it. `answer` gives whether it was sent; a second press meanwhile is none, and gives false. */
export function useVerdict(task: number) {
  const qc = useQueryClient();
  const { daemon } = useData();
  const { mutateAsync: ok } = useWrite('task.ok');
  const { mutateAsync: redo } = useWrite('task.redo');
  const mutationKey = [...verdictKey(daemon), task];
  // The Requests rows too: a pending verdict hides its row only until this settles, so a stale read would show it again.
  const again = () =>
    Promise.all([
      qc.refetchQueries({ queryKey: qk.task(daemon, task), type: 'all' }),
      qc.refetchQueries({ queryKey: qk.resource(daemon, 'requests.view') }),
    ]).catch(() => {});
  const { mutateAsync } = useMutation({
    mutationKey,
    mutationFn: async ({ confirm, note, images, ...v }: Pressed & { task: number }) => {
      if (!(await confirm())) return false;
      const params = { task, ready: v.ready };
      const words = note?.() ?? v.said;
      // A refusal (a newer result came) reads the task again too.
      try {
        await (
          v.ok
            ? ok({ ...params, ...(words && { note: words }) })
            : redo({ ...params, note: words, ...(images?.length && { images: [...images] }) })
        ).finally(again);
      } catch (e) {
        // Its end already holds: said as the result it is, the words typed for it left where they were.
        const settled = settledOf(e);
        if (!settled) throw e;
        noteSettled(settledKey(daemon, task), settled);
        return false;
      }
      return true;
    },
  });
  return {
    answer: async (v: Pressed) => (qc.isMutating({ mutationKey }) ? false : mutateAsync({ ...v, task })),
  };
}

/** The result of a verdict that was already settled elsewhere, for the task's page to say. */
export function useSettledVerdict(task: number) {
  const { daemon } = useData();
  return useSettled(settledKey(daemon, task));
}

/** Every verdict on its way, by task. */
export function usePendingVerdicts(): ReadonlyMap<number, PendingVerdict> {
  const { daemon } = useData();
  const list = useMutationState({
    filters: { mutationKey: verdictKey(daemon), status: 'pending' },
    select: (m) => {
      const { task, ok, said } = m.state.variables as Pressed & { task: number };
      return { task, ok, said, at: new Date(m.state.submittedAt).toISOString() };
    },
  });
  return new Map(list.map((v) => [v.task, v]));
}

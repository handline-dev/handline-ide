// A task's move to another machine: it shows on the task as its last action, which the answer already carries.
import type { Methods, TaskDetail } from '@handline/client';
import { edit } from '#src/cache.ts';
import { classify } from '#src/errors.ts';
import { keyOf, qk } from '#src/reads.ts';
import type { Patch } from '#src/write-spec.ts';

/** One said too late (the move is past waiting) is refused on its state: the bar goes on with the steps, and that is the answer. */
const tooLate = (e: unknown) => {
  const failure = classify(e);
  return failure.kind === 'refused' && failure.gate === 'state';
};

/** For the caller that awaits one of these: swallows the too-late refusal, throws the rest. */
export const unlessTooLate = (e: unknown): void => {
  if (!tooLate(e)) throw e;
};

const taskOf = (p: never) => (p as { task: number }).task;

export const placeWrites: Record<string, Patch> = {
  // The move shows on the agent's places, read again before the press stops standing for it.
  'agent.device.move': {
    confirm: (d, p) => [keyOf(d, 'agent.places', { agent: (p as { agent: string }).agent })],
  },
  // Move now and Cancel change the stage the agent's places carry.
  'agent.device.move_now': {
    asks: tooLate,
    confirm: (d, p) => [keyOf(d, 'agent.places', { agent: (p as { agent: string }).agent })],
  },
  // A press that came too late says nothing: the bar goes on with the steps. The account move and the settings switch share both.
  'agent.move_now': { asks: tooLate },
  'agent.move_cancel': { asks: tooLate },
  'agent.device.move_cancel': {
    asks: tooLate,
    confirm: (d, p) => [keyOf(d, 'agent.places', { agent: (p as { agent: string }).agent })],
  },
  'task.move': {
    touches: (d, p) => [qk.task(d, taskOf(p))],
    reconcile: (c, p, r) => {
      const { action } = r as Methods['task.move']['result'];
      edit<TaskDetail>({
        qc: c.qc,
        key: qk.task(c.d, taskOf(p)),
        // An event may have brought a later stage of this move, or its end, before the answer.
        fn: (t) => (t.last_action?.id === action.id ? t : { ...t, last_action: action }),
      });
    },
  },
};

// A task's move to another machine: it shows on the task as its last action, which the answer already carries.
import type { Methods, TaskDetail } from '@handline/client';
import { edit } from '#src/cache.ts';
import { keyOf, qk } from '#src/reads.ts';
import type { Patch } from '#src/write-spec.ts';

const taskOf = (p: never) => (p as { task: number }).task;

export const placeWrites: Record<string, Patch> = {
  // The move shows on the agent's places, read again before the press stops standing for it.
  'agent.device.move': {
    confirm: (d, p) => [keyOf(d, 'agent.places', { agent: (p as { agent: string }).agent })],
  },
  // Move now and Cancel change the stage the agent's places carry.
  'agent.device.move_now': {
    confirm: (d, p) => [keyOf(d, 'agent.places', { agent: (p as { agent: string }).agent })],
  },
  'agent.device.move_cancel': {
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

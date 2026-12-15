// The turns on a task (docs/design/turns.md): who acts now, and the chain below it, for a row or a task page.
import type { Task } from '@handline/client';
import { isPerson } from '#src/chat.ts';

export type Turns = Pick<Task, 'to' | 'state' | 'acting' | 'turns'>;

/** The founder acts on the task now: the top turn is theirs, so Give back can pass it. */
export const foundersTurn = (t: Turns, me: string): boolean =>
  t.state !== 'done' && t.state !== 'discarded' && !!t.turns?.length && isPerson(t.acting ?? '', me);

/** `founder ← handline.ui`: the top turn first, then each one below down to the owner; empty when no turn is open. */
export function turnChain(t: Turns, me: string, nameOf: (key: string) => string = (k) => k): string {
  if (!t.turns?.length) return '';
  const who = (n: string) => (isPerson(n, me) ? 'You' : nameOf(n));
  return [...t.turns.map((x) => x.agent).reverse(), t.to].map(who).join(' ← ');
}

/** Who reads a board: `me`, their key on it, and whether they are its only person. */
export interface Viewer {
  me: string;
  alone: boolean;
}

/** The task is a request the viewer made, themselves or through an agent they told. On a board of one person every request is theirs. */
export const askedByViewer = (t: Pick<Task, 'my_request' | 'requested_by'>, { me, alone }: Viewer): boolean =>
  !!t.my_request && (alone || isPerson(t.requested_by ?? '', me));

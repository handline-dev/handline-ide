// The press of a Ready's answer: Send back or Approve, held a few seconds so it can be undone.
import { verdictWord } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import { isRefused } from '#src/errors.ts';
import { useData } from '#src/data-context.ts';
import { undoable } from '#src/undo.ts';
import { useVerdict } from '#src/verdict.ts';

/** An answer's words by what they answer, until it is sent. */
const notes = new Map<string, string>();

/** A Ready task's answers, held a few seconds so they can be undone: `sendBack` with the words (or `note` read as it goes), `approve`,
 * `approveWith` words (`undone` when they did not go, with the error when it was one, `sent` when they did; `going` as the time to undo ends, before the answer). `keptNote` gives the words of such an answer that did not go (an Undo, a refusal). `pressed` runs at each press, `refused` takes the daemon's no. */
export function useVerdictPress(
  t: Pick<TaskDetail, 'id' | 'title' | 'review'>,
  { pressed, refused }: { pressed?: () => void; refused: (e: unknown) => void },
) {
  const { daemon } = useData();
  const { answer } = useVerdict(t.id);
  const keyOf = (answer: 'back' | 'approve') => `${daemon}:${t.id}:${answer}`;
  /** An answer went: words kept for either one were about the result it answered. */
  const forget = () => {
    notes.delete(keyOf('back'));
    notes.delete(keyOf('approve'));
  };
  const press = (p: {
    ok: boolean;
    said?: string;
    note?: () => string;
    going?: () => void;
    then?: () => void;
    undone?: (e?: unknown) => void;
  }) => {
    answer({
      ok: p.ok,
      ready: t.review?.comment ?? 0,
      said: p.said ?? '',
      note: p.note,
      confirm: async () => {
        const goes = await undoable(`${verdictWord(p.ok)} T${t.id} ${t.title}`);
        if (goes) p.going?.();
        return goes;
      },
    }).then(
      (sent) => (sent ? p.then?.() : p.undone?.()),
      (e) => {
        p.undone?.(e);
        if (isRefused(e)) refused(e);
      },
    );
    pressed?.();
  };
  const sendBack = (
    words: string,
    {
      note = () => words,
      going,
      then = () => {},
      undone,
    }: { note?: () => string; going?: () => void; then?: () => void; undone?: (e?: unknown) => void } = {},
  ) => {
    notes.set(keyOf('back'), words); // until it is sent: an Undo or a refusal gives the words back
    press({
      ok: false,
      said: note(),
      note,
      going,
      undone,
      then: () => {
        forget();
        then();
      },
    });
  };
  const approve = () => press({ ok: true, then: forget });
  const approveWith = (
    words: string,
    { going, undone, sent }: { going?: () => void; undone?: (e?: unknown) => void; sent?: () => void } = {},
  ) => {
    notes.set(keyOf('approve'), words);
    press({
      ok: true,
      said: words,
      going,
      undone,
      then: () => {
        forget();
        sent?.();
      },
    });
  };
  return { keptNote: (answer: 'back' | 'approve') => notes.get(keyOf(answer)), sendBack, approve, approveWith };
}

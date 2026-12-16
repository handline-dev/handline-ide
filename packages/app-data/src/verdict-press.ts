// The press of a Ready's answer: Send back or Approve, held a few seconds so it can be undone.
import { verdictWord } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import { isRefused } from '#src/errors.ts';
import { useData } from '#src/provider.ts';
import { undoable } from '#src/undo.ts';
import { useVerdict } from '#src/verdict.ts';

/** A Send back's words by what they answer, until it is sent. */
const notes = new Map<string, string>();

/** A Ready task's answers, held a few seconds so they can be undone: `sendBack` with the words (or `note` read as it goes), `approve`.
 * `keptNote` gives a Send back's words that did not go (an Undo, a refusal). `pressed` runs at each press, `refused` takes the daemon's no. */
export function useVerdictPress(
  t: Pick<TaskDetail, 'id' | 'title' | 'review'>,
  { pressed, refused }: { pressed?: () => void; refused: (e: unknown) => void },
) {
  const { daemon } = useData();
  const { answer } = useVerdict(t.id);
  const key = `${daemon}:${t.id}`;
  const press = (p: { ok: boolean; said?: string; note?: () => string; then?: () => void }) => {
    answer({
      ok: p.ok,
      ready: t.review?.comment ?? 0,
      said: p.said ?? '',
      note: p.note,
      confirm: () => undoable(`${verdictWord(p.ok)} T${t.id} ${t.title}`),
    }).then(
      (sent) => sent && p.then?.(),
      (e) => isRefused(e) && refused(e),
    );
    pressed?.();
  };
  const sendBack = (words: string, note = () => words, then = () => {}) => {
    notes.set(key, words); // until it is sent: an Undo or a refusal gives the words back
    press({
      ok: false,
      said: note(),
      note,
      then: () => {
        notes.delete(key);
        then();
      },
    });
  };
  return { keptNote: () => notes.get(key), sendBack, approve: () => press({ ok: true }) };
}

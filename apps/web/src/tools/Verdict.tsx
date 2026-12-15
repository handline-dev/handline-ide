// The founder's verdict on a Ready task: Send back or Approve, held a few seconds so it can be undone, then what they answered.
import { isPerson } from '@handline/app-core/shared';
import { lineCommentsText, redoLabel, verdictOf } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import { isRefused, useData, useNameOf, usePendingVerdicts, useVerdict } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { Check, Undo2 } from 'lucide-react';
import { taskPlace, useLineDrafts } from '#src/changes/lineDrafts.ts';
import { clock } from '#src/format/time.ts';
import { note } from '#src/tools/Review.tsx';
import { toBottom } from '#src/tools/TaskTurn.ts';
import { Ago } from '#src/ui/Ago.tsx';
import { Button } from '#src/ui/Button.tsx';
import { undoable } from '#src/ui/held.ts';
import { sayRefusal } from '#src/ui/refusal.tsx';

/** A Send back's words by what they answer, until it is sent. */
const notes = new Map<string, string>();

/** A Ready task's answers, held a few seconds so they can be undone: `sendBack` with the words (or `note` read as it goes), `approve`. */
export function useVerdictPress(t: TaskDetail) {
  const { daemon } = useData();
  const { answer } = useVerdict(t.id);
  const key = `${daemon}:${t.id}`;
  const press = (p: { ok: boolean; said?: string; note?: () => string; then?: () => void }) => {
    answer({
      ok: p.ok,
      ready: t.review?.comment ?? 0,
      said: p.said ?? '',
      note: p.note,
      confirm: () => undoable(`${p.ok ? 'Approved' : 'Sent back'} T${t.id} ${t.title}`),
    }).then(
      (sent) => sent && p.then?.(),
      (e) => isRefused(e) && sayRefusal(e),
    );
    toBottom(t.id);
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
  return { key, sendBack, approve: () => press({ ok: true }) };
}

/** A Ready task's buttons, or the answer given. While line comments on its code wait as drafts, a second Send back takes them as its note
 * (the whole text, typed to the agent), after asking for any words to add: sending comments alone never sends a task back. `onSendBack`
 * takes Send back somewhere to write it (the comment box) in place of the note window. */
export function Verdict({
  t,
  bare,
  onSendBack,
  approveLook = 'primary',
  oneLine,
}: {
  t: TaskDetail;
  /** No "Finish this task?": the card it ends asks it. */ bare?: boolean;
  onSendBack?: () => void;
  /** 'secondary' where another Approve on the page is the blue one. */
  approveLook?: 'primary' | 'secondary';
  /** Beside a title: never wraps, the title does. */ oneLine?: boolean;
}) {
  const { key, sendBack, approve } = useVerdictPress(t);
  const drafts = useLineDrafts(taskPlace(t.id));
  const pending = usePendingVerdicts().get(t.id);
  const n = drafts.list.length;
  const answered = verdictOf(t);
  if (pending) return <Given ok={pending.ok} at={pending.at} />;
  if (answered) return <Given {...answered} />;
  if (!t.review?.ready) return null;
  const redo = () =>
    void note({
      title: redoLabel(n),
      hint: 'Anything to add',
      go: 'Send back',
      icon: <Undo2 />,
      required: false,
      initial: notes.get(key),
    }).then((lead) => {
      if (lead === undefined) return;
      const sent = drafts.now();
      // As they are when it goes: edited or sent as a comment while it was held.
      let last = sent;
      sendBack(
        lead,
        () => {
          const now = drafts.now();
          last = now.length ? now : sent;
          return now.length || !lead ? lineCommentsText(last, { lead }) : lead;
        },
        () => drafts.drop(last.map((c) => c.id)),
      );
    });
  const sendBackWithNote = () =>
    void note({
      title: 'Send back',
      hint: 'What to change',
      go: 'Send back',
      icon: <Undo2 />,
      required: true,
      initial: notes.get(key),
    }).then((words) => words && sendBack(words));
  // In a title line, small, so the title keeps its room.
  const size = bare ? 'sm' : 'md';
  return (
    <span
      className={`flex ${oneLine ? 'shrink-0 flex-nowrap whitespace-nowrap' : 'flex-wrap'} items-center justify-end gap-2 text-sm text-muted`}
    >
      {!bare && <span className="mr-1">Finish this task?</span>}
      {n > 0 && (
        <Button size={size} icon={<Undo2 />} onClick={redo}>
          {redoLabel(n)}
        </Button>
      )}
      <Button size={size} icon={<Undo2 />} onClick={onSendBack ?? sendBackWithNote}>
        Send back
      </Button>
      <Button size={size} variant={approveLook} icon={<Check />} onClick={approve}>
        Approve
      </Button>
    </span>
  );
}

/** The answer given, with its giver's name when it was another person (`by`, a person's key). */
function Given({ ok, at, by }: { ok: boolean; at: string; by?: string }) {
  const me = useMe();
  const nameOf = useNameOf();
  const Icon = ok ? Check : Undo2;
  return (
    <span className="flex min-h-7 shrink-0 items-center justify-end gap-1 text-xs whitespace-nowrap text-muted">
      <Icon size={12} />
      {ok ? 'Approved' : 'Sent back'}
      {by && !isPerson(by, me) && ` by ${nameOf(by)}`} ·{' '}
      <time dateTime={at} title={clock(at)}>
        <Ago at={at} />
      </time>
    </span>
  );
}

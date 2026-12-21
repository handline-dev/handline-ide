// The founder's verdict on a Ready task: Send back or Approve, held a few seconds so it can be undone, then what they answered.
import { isPerson } from '@handline/app-core/shared';
import { SEND_BACK, lineCommentsText, redoLabel, verdictOf, verdictWord } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import type { BoxNote } from '#src/tools/boxNote.ts';
import { useNameOf, usePendingVerdicts, useVerdictPress } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { Check, Undo2 } from 'lucide-react';
import { taskPlace, useLineDrafts } from '#src/changes/lineDrafts.ts';
import { useLost } from '#src/connection/lost.ts';
import { note } from '#src/tools/Review.tsx';
import { toBottom } from '#src/tools/TaskTurn.ts';
import { Button } from '#src/ui/Button.tsx';
import { Ended } from '#src/ui/Ended.tsx';
import { KeyCap } from '#src/ui/KeyCap.tsx';
import { OWN_SEND, typing, useShortcut } from '#src/ui/shortcut.ts';
import { sayRefusal } from '#src/ui/refusal.tsx';

/** The task's answers (app-data's useVerdictPress) on its page: a press takes the page to its end, a refusal is said in a toast. */
export const useAnswer = (t: Pick<TaskDetail, 'id' | 'title' | 'review'>) =>
  useVerdictPress(t, { pressed: () => toBottom(t.id), refused: sayRefusal });

/** A Ready task's buttons, or the answer given. While line comments on its code wait as drafts, a second Send back takes them as its note
 * (the whole text, typed to the agent), after asking for any words to add: sending comments alone never sends a task back. `onSendBack`
 * takes Send back somewhere to write it (the comment box) in place of the note window. */
export function Verdict({
  t,
  bare,
  onSendBack,
  approveLook = 'primary',
  oneLine,
  boxNote,
  boxTaken = false,
}: {
  t: TaskDetail;
  /** No "Finish this task?": the card it ends asks it. */ bare?: boolean;
  onSendBack?: () => void;
  /** 'secondary' where another Approve on the page is the blue one. */
  approveLook?: 'primary' | 'secondary';
  /** Beside a title: never wraps, the title does. */ oneLine?: boolean;
  /** The comment box has something in it: Approve takes it along. */ boxNote?: BoxNote | null;
  /** The comment box is for something else (a Send back, a handover): Cmd+Enter sends that, and never approves. */ boxTaken?: boolean;
}) {
  const { keptNote, sendBack, approve: approveAlone } = useAnswer(t);
  const approve = boxNote?.approve ?? approveAlone;
  const held = boxNote?.waits;
  const drafts = useLineDrafts(taskPlace(t.id));
  const pending = usePendingVerdicts().get(t.id);
  const n = drafts.list.length;
  const answered = verdictOf(t);
  const lost = useLost();
  const open = !!t.review?.ready && !answered && !pending;
  const main = approveLook === 'primary' && open && !lost;
  // Cmd+Enter is the blue Approve's, from the comment box too, which would send with it.
  // Not while a syllable is being composed: the input method would write it into the emptied box.
  // A held key approves nothing: its press may have been for what closed over this page.
  const approveOnKey = (e: KeyboardEvent) => {
    if (!e.repeat && !boxTaken) approve();
  };
  useShortcut('task.approveMain', approveOnKey, {
    on: main && !held && !boxNote?.busy,
    capture: true,
    stop: true,
    when: (e) => !e.isComposing && !(boxTaken && typing(e.target)) && !(e.target instanceof Element && e.target.closest(`[${OWN_SEND}]`)),
  });
  if (pending) return <Given ok={pending.ok} at={pending.at} />;
  if (answered) return <Given {...answered} />;
  if (!t.review?.ready) return null;
  const redo = () =>
    void note({
      title: redoLabel(n),
      hint: 'Anything to add',
      go: SEND_BACK.label,
      icon: <Undo2 />,
      required: false,
      initial: keptNote('back'),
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
      title: SEND_BACK.label,
      hint: SEND_BACK.hint,
      go: SEND_BACK.label,
      icon: <Undo2 />,
      required: true,
      initial: keptNote('back'),
    }).then((words) => words && sendBack(words));
  // In a title line, small, so the title keeps its room.
  const size = bare ? 'sm' : 'md';
  return (
    <span
      className={`flex ${oneLine ? 'shrink-0 flex-nowrap whitespace-nowrap' : 'flex-wrap'} items-center justify-end gap-2 text-sm text-muted`}
    >
      {!bare && <span className="mr-1">Finish this task?</span>}
      {n > 0 && (
        <Button size={size} icon={<Undo2 />} disabled={lost} onClick={redo}>
          {redoLabel(n)}
        </Button>
      )}
      <Button size={size} icon={<Undo2 />} disabled={lost} onClick={onSendBack ?? sendBackWithNote} shortcut="task.sendBack">
        {SEND_BACK.label}
      </Button>
      <Button
        size={size}
        variant={approveLook}
        icon={<Check />}
        disabled={lost || !!held}
        busy={boxNote?.busy}
        title={held}
        onClick={approve}
        shortcut="task.approve"
      >
        {boxNote ? 'Approve with note' : 'Approve'}
        {main && !boxTaken && <KeyCap id="task.approveMain" />}
      </Button>
    </span>
  );
}

/** The answer given, with its giver's name when it was another person (`by`, a person's key). */
function Given({ ok, at, by }: { ok: boolean; at: string; by?: string }) {
  const me = useMe();
  const nameOf = useNameOf();
  const who = by && !isPerson(by, me) ? ` by ${nameOf(by)}` : '';
  return (
    <span className="shrink-0 whitespace-nowrap">
      <Ended icon={ok ? Check : Undo2} said={`${verdictWord(ok)}${who}`} at={at} />
    </span>
  );
}

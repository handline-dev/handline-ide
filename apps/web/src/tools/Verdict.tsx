// The founder's verdict on a Ready task: Send back or Approve, held a few seconds so it can be undone, then what they answered.
import { isPerson } from '@handline/app-core/shared';
import { SEND_BACK, lineCommentsText, redoLabel, verdictOf, verdictWord } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import {
  openApproveNote,
  openSendBack,
  useNameOf,
  usePendingVerdicts,
  useSettledVerdict,
  useVerdictPress,
  type Settled,
} from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { Check, ChevronDown, Minus, Undo2, X } from 'lucide-react';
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
 * (the whole text, typed to the agent), after asking for any words to add: sending comments alone never sends a task back. Send back and
 * the chevron beside Approve put the task's comment box in that mode, where the words are written; Approve itself goes at once. */
export function Verdict({
  t,
  bare,
  approveLook = 'primary',
  oneLine,
}: {
  t: TaskDetail;
  /** No "Finish this task?": the card it ends asks it. */ bare?: boolean;
  /** 'secondary' where another Approve on the page is the blue one. */
  approveLook?: 'primary' | 'secondary';
  /** Beside a title: never wraps, the title does. */ oneLine?: boolean;
}) {
  const { keptNote, sendBack, approve } = useAnswer(t);
  const drafts = useLineDrafts(taskPlace(t.id));
  const pending = usePendingVerdicts().get(t.id);
  const settled = useSettledVerdict(t.id);
  const n = drafts.list.length;
  // A pull request's Approve is what it does: merge it, or hand it back to be fixed.
  const yes = t.review?.pull?.kind === 'merge' ? 'Merge' : t.review?.pull?.kind === 'fix' ? 'Fix' : 'Approve';
  const answered = verdictOf(t);
  const lost = useLost();
  const open = !!t.review?.ready && !answered && !pending;
  const main = approveLook === 'primary' && open && !lost;
  // Cmd+Enter is the blue Approve's, but not from a text box, where it sends what is written there.
  // A held key approves nothing: its press may have been for what closed over this page.
  const approveOnKey = (e: KeyboardEvent) => {
    if (!e.repeat) approve();
  };
  useShortcut('task.approveMain', approveOnKey, {
    on: main,
    capture: true,
    stop: true,
    when: (e) => !e.isComposing && !typing(e.target) && !(e.target instanceof Element && e.target.closest(`[${OWN_SEND}]`)),
  });
  if (settled) return <SettledLine settled={settled} />;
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
      sendBack(lead, {
        note: () => {
          const now = drafts.now();
          last = now.length ? now : sent;
          return now.length || !lead ? lineCommentsText(last, { lead }) : lead;
        },
        then: () => drafts.drop(last.map((c) => c.id)),
      });
    });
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
      <Button size={size} icon={<Undo2 />} disabled={lost} onClick={() => openSendBack(t.id)} shortcut="task.sendBack">
        {SEND_BACK.label}
      </Button>
      <span className="flex items-center">
        <Button
          size={size}
          variant={approveLook}
          icon={<Check />}
          disabled={lost}
          onClick={approve}
          shortcut="task.approve"
          className="rounded-r-none"
        >
          {yes}
          {main && <KeyCap id="task.approveMain" />}
        </Button>
        <Button
          size={size}
          variant={approveLook}
          icon={<ChevronDown />}
          disabled={lost}
          onClick={() => openApproveNote(t.id)}
          aria-label={`${yes} with a note`}
          title={`${yes} with a note`}
          className="-ml-px rounded-l-none"
        />
      </span>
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

const WENT = ['approved', 'answered', 'allowed'];
const GONE = ['removed', 'ended', 'withdrawn', 'expired'];

/** The answer that was already given elsewhere, in the buttons' place: the daemon's own sentence, shown as it is. */
function SettledLine({ settled }: { settled: Settled }) {
  const icon = WENT.includes(settled.outcome) ? Check : GONE.includes(settled.outcome) ? Minus : X;
  return (
    <span className="shrink-0 whitespace-nowrap">
      <Ended icon={settled.same ? Check : icon} said={settled.reason} at={settled.at} ok={settled.same} />
    </span>
  );
}

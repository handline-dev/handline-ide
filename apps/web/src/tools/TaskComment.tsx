// The box under a task: a comment (the chat's own box, with @ and / and files), who it will reach, and someone to hand the task to with it.
import { useShortcutButton } from '#src/ui/shortcut.ts';
import { ownerOf, previewText, toRefs, withImages } from '@handline/app-core/shared';
import { SEND_BACK, answeredAsks, foundersTurn, othersTurn, taskParties, turnReply, type TaskReply } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import {
  closeSendBack,
  useDirectory,
  useGiveBack,
  useNameOf,
  useApproveNoteOpen,
  useCommentReach,
  useModeRepeats,
  useSendBackOpen,
  useWrite,
} from '@handline/app-data';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Check, CornerDownRight, Eye, Flag, Timer, Trash2, Undo2, UserRound, X } from 'lucide-react';
import { useLost } from '#src/connection/lost.ts';
import { namedUploads, type Hand } from '#src/tools/boxNote.ts';
import { useAnswer } from '#src/tools/Verdict.tsx';
import type { Attachments } from '#src/chat/attachments.tsx';
import { Composer } from '#src/chat/Composer.tsx';
import { useHoldLine, WakeLine } from '#src/chat/agent/HoldBar.tsx';
import type { Command } from '#src/chat/Suggest.tsx';
import { AssignPicker } from '#src/tools/TaskFields.tsx';
import { useDiscardAsking } from '#src/requests/discardAsking.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { useMe } from '@handline/app-react';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Page } from '#src/ui/Page.tsx';

import { sayRefusal } from '#src/ui/refusal.tsx';
import { toast } from '#src/ui/toast.tsx';

/** The box's element, as state too: a command of its own list asks at it, and that list is made while drawing. */
function useBoxElement() {
  const lit = useRef<HTMLDivElement>(null);
  const [boxEl, setBoxEl] = useState<HTMLDivElement | null>(null);
  const setBox = useCallback((el: HTMLDivElement | null) => {
    lit.current = el;
    setBoxEl(el);
  }, []);
  return { lit, boxEl, setBox };
}

/** Who the comment reaches, read at a glance: past three names, the first two and a count, all of them on hover. */
function Reaches({ names }: { names: string[] }) {
  const shown = names.length > 3 ? `${names.slice(0, 2).join(', ')} +${names.length - 2}` : names.join(', ');
  return (
    <span className="flex min-w-0 items-center gap-1 px-1 text-xs text-muted" title={names.join(', ')}>
      <Eye size={13} className="shrink-0" aria-label="Reaches" />
      <span className="truncate">{shown}</span>
    </span>
  );
}

/** An Approve with words, written in the box: the mode's row, its empty box's ask, and its button. */
const APPROVE_NOTE = { label: 'Approve', row: 'Approve with note', hint: 'Note' } as const;

/** The commands that end a task. */
const SETTLES = new Set(['done', 'discard']);

export function CommentBox({
  t,
  reply: asked,
  typing,
  quoted,
  setReply,
  attach,
  draft,
  setDraft,
  hand: { to, setTo, take },
  onSent,
}: {
  t: TaskDetail;
  reply: TaskReply | null;
  /** Changed when the box is to take the keys (Answer in task). */
  typing?: number;
  /** Counts quotes put in the draft: the box takes the keys after each. */
  quoted?: number;
  setReply: (next: TaskReply | null | ((reply: TaskReply | null) => TaskReply | null)) => void;
  attach: Attachments;
  draft: string;
  setDraft: (next: string | ((d: string) => string)) => void;
  hand: Hand;
  onSent: () => void;
}) {
  const me = useMe();
  const dir = useDirectory();
  const nameOf = useNameOf();
  // On the founder's turn the box answers it, unless a comment was picked to reply to.
  // A Ready task is answered by OK or Redo; the box sends a plain comment.
  const turn = foundersTurn(t, me) && !t.review?.ready ? t.turns?.at(-1) : undefined;
  // Another person's turn can be given back from the empty box, never answered for them.
  const other = t.review?.ready ? null : othersTurn(t, me);
  const picked = asked?.turn ? null : asked;
  const reply = picked ?? (turn ? turnReply(t) : null);
  const back = useGiveBack();
  // An answer pressed now would go out whenever the connection is back; a comment waits for it, as a message does.
  const lost = useLost();
  const verdict = useAnswer(t);
  const ready = !!t.review?.ready;
  const backing = useSendBackOpen(t.id) && ready;
  const approving = useApproveNoteOpen(t.id) && ready;
  const moded = backing || approving;
  // Pressing the mode already open lights the box up as a line that just changed is, and the box takes focus (focusOn).
  const repeats = useModeRepeats(t.id);
  const { lit, boxEl, setBox } = useBoxElement();
  useEffect(() => {
    const el = lit.current;
    if (!el || !repeats) return;
    el.classList.remove('just-changed');
    void el.offsetWidth;
    el.classList.add('just-changed');
    const timer = setTimeout(() => el.classList.remove('just-changed'), 2500);
    return () => clearTimeout(timer);
  }, [repeats, lit]);
  const giveBack = (button: HTMLElement) =>
    confirmAt(button, {
      title: other ? `Give back ${nameOf(other)}'s turn?` : 'Give back with no answer?',
      message: `${nameOf(t.turns?.at(-1)?.by ?? '')} goes on without ${other ? `an answer from ${nameOf(other)}` : 'one'}`,
      confirmText: 'Give back',
      icon: <Undo2 />,
      run: () => back.giveAsync(t.id),
    });
  // Sent back with nothing written: asked once more, as the agent then has only what is already on the task.
  const backBare = async (button: HTMLElement) => {
    const yes = await confirmAt(button, {
      title: 'Send back without a note?',
      // eslint-disable-next-line handline/copy -- the agreed words of the ask
      message: `${nameOf(t.to ?? '')} goes by the comments already on this task`,
      confirmText: SEND_BACK.label,
      icon: <Undo2 />,
    });
    if (yes) send('');
  };
  const read = useWrite('inbox.mark_read', undefined, { silent: true });
  const box = `task:${t.id}`;
  const add = useWrite('task.comment.add', String(t.id));
  const edit = useWrite('task.edit');
  // The line over the box takes its slot only while the holder wakes: an empty one would still cost the 8 px gap.
  const waking = useHoldLine(t.to ?? '')?.act === 'waking';
  const reach = useCommentReach(t, draft, to);
  const done = useWrite('task.done', undefined, { sayRefused: sayRefusal });
  const discard = useWrite('task.discard', undefined, { sayRefused: sayRefusal });
  const asking = useDiscardAsking();
  // Not gone on with, the box gets the command back.
  const discardTask = async () => {
    // At the box's send button, where its other questions stand (Give back, Send back).
    const send = boxEl?.querySelector<HTMLElement>('button[type=submit]');
    const how = send && (await asking(send, t.request === t.id ? [t.id] : []));
    if (how) discard.mutate({ task: t.id, ...how });
    else setDraft((d) => d || '/discard');
  };
  const change = (p: { owner?: string; priority?: 1 | 2 | 3; time_box?: string }) => edit.mutate({ task: t.id, ...p });
  const commands: Command[] = [
    {
      name: 'done',
      hint: 'Mark it done',
      icon: <Check size={14} />,
      run: () => done.mutate({ task: t.id }),
    },
    {
      name: 'assign',
      hint: 'Give it to someone',
      takes: 'name',
      icon: <UserRound size={14} />,
      run: (a) => change({ owner: a.replace(/^@/, '') }),
    },
    {
      name: 'priority',
      hint: '1, 2 or 3',
      takes: '1-3',
      icon: <Flag size={14} />,
      run: (a) => (/^[123]$/.test(a) ? change({ priority: Number(a) as 1 | 2 | 3 }) : toast('Priority: 1, 2 or 3', { tone: 'warning' })),
    },
    {
      name: 'timebox',
      hint: 'Like 45m, 2h, 1d',
      takes: 'length',
      icon: <Timer size={14} />,
      run: (a) => (/^(\d+d)?(\d+h)?(\d+m)?$/.test(a) && a ? change({ time_box: a }) : toast('A length: 45m, 2h, 1d', { tone: 'warning' })),
    },
    {
      name: 'discard',
      hint: 'Discard it',
      icon: <Trash2 size={14} />,
      run: () => void discardTask(),
    },
  ];
  const send = (body: string, ids: string[] = []) => {
    if (backing) {
      const note = withImages(toRefs(dir, body), namedUploads(ids));
      // Taken back, or already settled elsewhere: what was typed goes back into the reply box.
      verdict.sendBack(note, { undone: () => setDraft((d) => d || body) });
      closeSendBack();
      return;
    }
    if (approving) {
      const note = withImages(toRefs(dir, body), namedUploads(ids));
      if (note.trim()) verdict.approveWith(note, { undone: () => setDraft((d) => d || body) });
      else verdict.approve();
      closeSendBack();
      return;
    }
    // One write: with a new assignee the daemon moves the task and tells the comment to it, never to the one it leaves.
    // An answer to a comment that asked the founder ends the wait: the open asks are closed with it.
    const answers = answeredAsks(t, reply, me);
    onSent();
    const restoreAssignment = take();
    // A promise, not mutate's callbacks: the person may leave the task before the answer.
    add
      .mutateAsync({
        task: t.id,
        text: withImages(toRefs(dir, body), namedUploads(ids)),
        ...(reply?.id != null ? { reply: reply.id } : {}),
        ...(to ? { owner: to } : {}),
      })
      .then(
        () => {
          if (answers.length) read.mutate({ ids: answers });
        },
        // Refused, the box gets its words and its assignee back.
        () => {
          setDraft((d) => d || body);
          restoreAssignment?.();
        },
      );
    setReply((current) => (current === asked ? null : current));
  };
  // Answering the founder's turn, not handing the task on: the box ends the turn, and empty it gives the turn back with no words.
  const answering = !!turn && !picked && !to;
  const passable = answering || (!!other && !picked && !to);
  const assignKey = useShortcutButton('task.assign', {});
  // What the button does with nothing written; unset, it stays disabled.
  const onEmpty = () => {
    if (lost) return undefined;
    if (backing) return { label: SEND_BACK.label, icon: Undo2, run: (button: HTMLElement) => void backBare(button) };
    if (approving) return { label: APPROVE_NOTE.label, icon: Check, run: () => void send('') };
    if (passable)
      return { label: 'Give back', icon: Undo2, run: (button: HTMLElement) => void giveBack(button), shortcut: 'task.giveBack' as const };
    return undefined;
  };
  const modeRow = (
    <div role="status" className="flex min-w-0 items-center gap-1.5 text-xs text-muted">
      {backing ? <Undo2 size={14} className="shrink-0" /> : <Check size={14} className="shrink-0" />}
      <span className="min-w-0 flex-1 truncate">{backing ? SEND_BACK.to(nameOf(t.to ?? '')) : APPROVE_NOTE.row}</span>
      <IconButton className="size-6!" label={backing ? 'Cancel send back' : 'Cancel approve'} onClick={closeSendBack}>
        <X size={14} />
      </IconButton>
    </div>
  );
  return (
    <Page>
      <div ref={setBox} className="rounded-md">
        <Composer
          agent={box}
          commands={lost ? commands.filter((c) => !SETTLES.has(c.name)) : commands}
          mentionFirst={[...new Set(taskParties(t).map((k) => ownerOf(dir, k)))]}
          mentionPeople
          sendLabel={backing ? SEND_BACK.label : approving ? APPROVE_NOTE.label : answering ? 'Answer' : undefined}
          onEmpty={onEmpty()}
          locked={back.pending || ((backing || approving) && lost)}
          focusOn={
            picked || typing || quoted || moded ? `${picked?.id ?? picked?.text}|${typing}|${quoted}|${moded}|${repeats}` : undefined
          }
          above={
            moded ? (
              modeRow
            ) : answering ? null : !picked ? (
              waking && t.to && <WakeLine agent={t.to} />
            ) : (
              <div role="status" className="flex min-w-0 items-center gap-1.5 text-xs text-muted">
                <CornerDownRight size={14} className="shrink-0" />
                <span className="min-w-0 flex-1 truncate">
                  {`Replying to ${nameOf(picked.author)}: ${previewText(dir, picked.text.replaceAll(`<@${me}>`, ''))}`}
                </span>
                <IconButton className="size-6!" label="Drop the reply" onClick={() => setReply(null)}>
                  <X size={14} />
                </IconButton>
              </div>
            )
          }
          placeholder={
            backing
              ? SEND_BACK.hint
              : approving
                ? APPROVE_NOTE.hint
                : to
                  ? `Comment and assign to ${nameOf(to)}`
                  : answering
                    ? `Your answer to ${nameOf(turn.by)}`
                    : reach.length
                      ? `Reply to ${reach.map(nameOf).join(', ')} on T${t.id}`
                      : `Comment on T${t.id}`
          }
          draft={draft}
          setDraft={setDraft}
          attach={attach}
          leading={
            <AssignPicker
              t={t}
              onPick={(a) => setTo(a === t.to ? null : a)}
              trigger={
                <button
                  type="button"
                  {...assignKey}
                  className="flex h-7 items-center gap-1 rounded-md px-2 text-xs text-muted hover:bg-hover/30 hover:text-fg"
                >
                  <UserRound size={14} />
                  {to ? `Assign to ${nameOf(to)}` : 'Assign'}
                </button>
              }
            />
          }
          trailing={
            <>
              {to && (
                <IconButton label="Keep the assignee" onClick={() => setTo(null)}>
                  <X size={14} />
                </IconButton>
              )}
              <Reaches names={reach.map(nameOf)} />
            </>
          }
          onSend={send}
        />
      </div>
    </Page>
  );
}

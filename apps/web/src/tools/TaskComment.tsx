// The box under a task: a comment (the chat's own box, with @ and / and files), who it will reach, and someone to hand the task to with it.
import { KeyCap } from '#src/ui/KeyCap.tsx';
import { useShortcutButton } from '#src/ui/shortcut.ts';
import { ownerOf, previewText, refsIn, toRefs, withImages } from '@handline/app-core/shared';
import { SEND_BACK, foundersTurn, openAsks, othersTurn, turnReply, type TaskReply } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import {
  closeSendBack,
  knownAttachments,
  useAgents,
  useDirectory,
  useGiveBack,
  useNameOf,
  useRead,
  useSendBackOpen,
  useServes,
  useWrite,
} from '@handline/app-data';
import { Check, CornerDownRight, Eye, Flag, Timer, Trash2, Undo2, UserRound, X } from 'lucide-react';
import { useLost } from '#src/connection/lost.ts';
import { useAnswer } from '#src/tools/Verdict.tsx';
import { useState } from 'react';
import type { Attachments } from '#src/chat/attachments.tsx';
import { Composer } from '#src/chat/Composer.tsx';
import { WakeLine } from '#src/chat/agent/HoldBar.tsx';
import type { Command } from '#src/chat/Suggest.tsx';
import { AssignPicker } from '#src/tools/TaskFields.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { useMe } from '@handline/app-react';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Page } from '#src/ui/Page.tsx';

import { sayRefusal } from '#src/ui/refusal.tsx';
import { toast } from '#src/ui/toast.tsx';

/** Who a comment reaches by its own words, as the daemon tells it: the agents it names, or the assignee when it names none; `text` as it
 * is sent (toRefs). The daemon's own answer (task.comment.recipients) comes first where it is served. */
const readers = (owner: string, text: string, known: string[]) => {
  const named = [...new Set(refsIn(text).filter((n) => known.includes(n)))];
  return named.length ? named : [owner];
};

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

/** A task's parties, for the @ list: who acts on it now, its turns, its owner, who it answers to, who opened it, who held or passed it,
 *  then whoever wrote on it, newest first. */
const parties = (t: TaskDetail): string[] => [
  ...new Set([
    ...(t.acting ? [t.acting] : []),
    ...[...(t.turns ?? [])].reverse().map((x) => x.agent),
    t.to,
    t.asker,
    t.from,
    ...[...t.timeline]
      .reverse()
      .filter((e) => e.kind === 'handoff' || e.kind === 'turn')
      .flatMap((e) => e.who.split('→').map((x) => x.trim())),
    ...[...t.comments].reverse().map((m) => m.author),
  ]),
];

/** The commands that end a task. */
const SETTLES = new Set(['done', 'discard']);

export function CommentBox({
  t,
  reply: asked,
  typing,
  quoted,
  onDrop,
  attach,
  draft,
  setDraft,
  onSent,
}: {
  t: TaskDetail;
  reply: TaskReply | null;
  /** Changed when the box is to take the keys (Answer in task). */
  typing?: number;
  /** Counts quotes put in the draft: the box takes the keys after each. */
  quoted?: number;
  onDrop: () => void;
  attach: Attachments;
  draft: string;
  setDraft: (next: string | ((d: string) => string)) => void;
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
  const backing = useSendBackOpen(t.id) && !!t.review?.ready;
  const giveBack = (button: HTMLElement) =>
    confirmAt(button, {
      title: other ? `Give back ${nameOf(other)}'s turn?` : 'Give back with no answer?',
      message: `${nameOf(t.turns?.at(-1)?.by ?? '')} goes on without ${other ? `an answer from ${nameOf(other)}` : 'one'}`,
      confirmText: 'Give back',
      icon: <Undo2 />,
      run: () => back.giveAsync(t.id),
    });
  const read = useWrite('inbox.mark_read');
  const box = `task:${t.id}`;
  const add = useWrite('task.comment.add', String(t.id));
  const edit = useWrite('task.edit');
  // Someone to hand it to with this comment; none keeps the owner.
  const [to, setTo] = useState<string | null>(null);
  const known = useAgents().data?.agents.map((a) => a.key) ?? [];
  const sent = toRefs(dir, draft);
  // Who it reaches, as the daemon will tell it (the assignee, each @name, and for the founder on a task no agent holds who it answers to); asked again
  // only when the @names change. A handover with it, or a daemon without the call, falls back to the assignee and the @names.
  const named = readers('', sent, known)
    .filter(Boolean)
    .map((k) => `<@${k}>`)
    .join(' ');
  const served = useServes('task.comment.recipients').served;
  const told = useRead('task.comment.recipients', { task: t.id, text: named }, { enabled: served && !to, keepRows: true }).data?.recipients;
  // A seat reads as its agent, so an agent and its temp are one name here.
  const reach = [...new Set((!to && told ? told.map((r) => r.agent) : readers(to ?? t.to, sent, known)).map((k) => ownerOf(dir, k)))];
  const done = useWrite('task.done');
  const discard = useWrite('task.discard');
  const change = (p: { owner?: string; priority?: 1 | 2 | 3; time_box?: string }) => edit.mutate({ task: t.id, ...p });
  const commands: Command[] = [
    {
      name: 'done',
      hint: 'Mark it done',
      icon: <Check size={14} />,
      run: () => done.mutate({ task: t.id }, { onError: sayRefusal }),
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
      run: () => discard.mutate({ task: t.id }, { onError: sayRefusal }),
    },
  ];
  /** Every upload is named in the text by its id: `files` takes only paths on the daemon's machine, which a browser upload has none of. */
  const uploads = (ids: string[]) => {
    const known = knownAttachments(ids);
    return ids.map((id) => ({ id, name: known.find((a) => a.id === id)?.name ?? '' }));
  };
  const send = (body: string, ids: string[] = []) => {
    if (backing) {
      const note = withImages(toRefs(dir, body), uploads(ids));
      verdict.sendBack(note);
      closeSendBack();
      return;
    }
    // One write: with a new assignee the daemon moves the task and tells the comment to it, never to the one it leaves.
    // An answer to a comment that asked the founder ends the wait: the open asks are closed with it.
    const answers = reply?.text.includes(`<@${me}>`) ? openAsks(t, me).map((r) => r.id) : [];
    onSent();
    // A promise, not mutate's callbacks: the person may leave the task before the answer.
    add
      .mutateAsync({
        task: t.id,
        text: withImages(toRefs(dir, body), uploads(ids)),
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
          if (to) setTo(to);
        },
      );
    setTo(null);
    onDrop();
  };
  // Answering the founder's turn, not handing the task on: the box ends the turn, and empty it gives the turn back with no words.
  const answering = !!turn && !picked && !to;
  const passable = answering || (!!other && !picked && !to);
  const assignKey = useShortcutButton('task.assign', {});
  const backingRow = (
    <div role="status" className="flex min-w-0 items-center gap-1.5 text-xs text-muted">
      <Undo2 size={14} className="shrink-0" />
      <span className="min-w-0 flex-1 truncate">{SEND_BACK.to(nameOf(t.to ?? ''))}</span>
      <IconButton className="size-6!" label="Cancel send back" onClick={closeSendBack}>
        <X size={14} />
      </IconButton>
    </div>
  );
  return (
    <Page>
      <Composer
        agent={box}
        commands={lost ? commands.filter((c) => !SETTLES.has(c.name)) : commands}
        mentionFirst={[...new Set(parties(t).map((k) => ownerOf(dir, k)))]}
        mentionPeople
        sendLabel={backing ? SEND_BACK.label : answering ? 'Answer' : undefined}
        onEmpty={
          passable && !backing && !lost
            ? { label: 'Give back', icon: Undo2, run: (button) => void giveBack(button), shortcut: 'task.giveBack' }
            : undefined
        }
        locked={back.pending || (backing && lost)}
        focusOn={picked || typing || quoted || backing ? `${picked?.id ?? picked?.text}|${typing}|${quoted}|${backing}` : undefined}
        above={
          backing ? (
            backingRow
          ) : answering ? null : !picked ? (
            t.to && <WakeLine agent={t.to} />
          ) : (
            <div role="status" className="flex min-w-0 items-center gap-1.5 text-xs text-muted">
              <CornerDownRight size={14} className="shrink-0" />
              <span className="min-w-0 flex-1 truncate">
                {`Replying to ${nameOf(picked.author)}: ${previewText(dir, picked.text.replaceAll(`<@${me}>`, ''))}`}
              </span>
              <IconButton className="size-6!" label="Drop the reply" onClick={onDrop}>
                <X size={14} />
              </IconButton>
            </div>
          )
        }
        placeholder={
          backing
            ? SEND_BACK.hint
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
                <KeyCap id="task.assign" />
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
    </Page>
  );
}

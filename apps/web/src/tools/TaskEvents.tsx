import { AgentNotes, SummaryLines, type Summary } from '#src/tools/ReadySummary.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { Face, Name } from '#src/ui/Face.tsx';
// An Activity line's parts: its round mark, its hover row, a comment (the founder's open turn among them), and a change in words.
import type { ActivityItem } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import { isPerson, ownerOf, clockTime } from '@handline/app-core/shared';
import { addressText, toldOf } from '@handline/app-core/tasks';
import { useMe } from '@handline/app-react';
import { useDirectory, useNameOf, useWrite } from '@handline/app-data';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { Check, CircleDot, Clock, Hand, Pencil, Play, Send, Trash2, Undo2, UserRound } from 'lucide-react';
import { createContext, useContext, useState, type ReactNode, type KeyboardEvent, type MouseEvent } from 'react';
import { Reference } from '#src/chat/ChatLine.tsx';
import { Actions, CopyButton } from '#src/chat/MessageActions.tsx';
import { useReadingOf } from '#src/chat/voice/Listen.tsx';
import { MessageImages } from '#src/chat/MessageImages.tsx';
import { ReadBy } from '#src/tools/ReadBy.tsx';
import { showComment } from '#src/tools/TaskTurn.ts';
import { OpenPage } from '#src/tools/OpenPage.tsx';
import { showHistory } from '#src/tools/TaskDiff.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { OWN_SEND } from '#src/ui/shortcut.ts';
import { TaskQuotable } from '#src/tools/taskQuote.tsx';

export type Turn = NonNullable<TaskDetail['turns']>[number];

const EVENT_ICON = { Hand, UserRound, Check, Trash2, Pencil, Undo2, Send, Play, CircleDot };

/** Under a line, as under a chat message: its buttons and time on hover; the row keeps its height hidden, as the space between lines. */
export function HoverRow({
  at,
  edited,
  onEdited,
  children,
}: {
  at: string;
  edited?: boolean;
  onEdited?: () => void;
  children?: ReactNode;
}) {
  return (
    <div className="mb-0.5 flex h-6 items-center gap-1.5 text-xs text-muted opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
      {children}
      <time dateTime={at} title={clockTime(at)}>
        <Ago at={at} />
        {edited && !onEdited && ' · edited'}
      </time>
      {edited && onEdited && (
        <button type="button" onClick={onEdited} className="underline decoration-dotted hover:text-fg">
          · edited
        </button>
      )}
    </div>
  );
}

/** The small round mark before each line of the activity. */
export function Mark({ icon: Icon }: { icon: typeof Check }) {
  return (
    <span className="grid size-6 shrink-0 place-items-center rounded-full bg-surface text-muted">
      <Icon size={12} />
    </span>
  );
}

/** True on a story's sub-task that waits for the founder's verdict: its open turn reads Ready for you, its pictures small. */
export const ReadyTurn = createContext(false);

/** "Later · Sun 20" while the viewer has put the task off: its open turn reads that, quiet, instead of Your turn. */
export const LaterTurn = createContext<string | null>(null);

function TurnWord({ word }: { word: string }) {
  const later = useContext(LaterTurn);
  return later ? (
    <span className="inline-flex items-center gap-1 text-xs font-normal text-muted">
      <Clock size={12} />
      {later}
    </span>
  ) : (
    <span className="text-xs font-medium text-warning-text">{word}</span>
  );
}

/** A change in words, and the text behind it. The founder's open turn (`turn`) sits on the warm ground marked Waiting for you, as an open comment does, and reads the question
 * as it now is, with its older texts behind "edited"; answered, it stays as a plain row. */
export function EventRow({
  i,
  fresh,
  turn,
  verdict,
  summary,
}: {
  i: ActivityItem;
  fresh: string;
  turn?: Turn;
  verdict?: ReactNode;
  summary?: Summary;
}) {
  const ready = useContext(ReadyTurn);
  const later = useContext(LaterTurn);
  const me = useMe();
  const word = ready ? 'Ready' : 'Your turn';
  const note = turn?.ask || i.note;
  const earlier = turn?.earlier ?? [];
  return (
    <div
      data-turn-open={turn ? '' : undefined}
      className={`group relative isolate flex gap-2.5 text-xs text-muted ${turn && !later ? '-mx-3 mb-3 rounded-lg bg-warning/10 px-3 pt-2' : ''}`}
    >
      {fresh && (
        <span
          aria-hidden
          className={`pointer-events-none absolute -z-10 rounded-lg ${fresh} ${turn && !later ? 'inset-0' : '-inset-x-3 -inset-y-1'}`}
        />
      )}
      <Mark icon={EVENT_ICON[i.icon ?? 'CircleDot']} />
      <div className="flex min-w-0 flex-1 flex-col pt-0.5">
        <div className="flex flex-col rounded-md">
          {turn ? (
            <span className="font-medium text-fg">
              <span className="font-normal text-muted">{i.line}</span> <TurnWord word={word} />
            </span>
          ) : (
            <span>{i.line}</span>
          )}
          {summary && (
            <div className="mt-1 flex flex-col gap-1 text-fg">
              <SummaryLines summary={summary} />
              {note && (
                <AgentNotes who={i.who.split('→')[0].trim()}>
                  <TaskQuotable on={!isPerson(i.who, me)}>
                    <Markdown text={note} />
                  </TaskQuotable>
                </AgentNotes>
              )}
            </div>
          )}
          {note && !summary && (
            <div className="mt-1 border-l-2 border-border pl-3 text-sm text-fg">
              <TaskQuotable on={!isPerson(i.who, me)}>
                <Markdown text={note} />
              </TaskQuotable>
            </div>
          )}
          {verdict && <div className="mt-2 text-sm text-fg">{verdict}</div>}
        </div>
        <HoverRow
          at={i.at}
          edited={!!turn?.edited}
          onEdited={
            turn?.edited && earlier.length
              ? () =>
                  showHistory('Versions of the question', [
                    ...earlier.map((e) => ({ text: e.ask, at: e.at, by: turn.by })),
                    { text: turn.ask ?? '', at: turn.edited ?? '', by: turn.by },
                  ])
              : undefined
          }
        >
          {note && <CopyButton text={note} />}
        </HoverRow>
      </div>
    </div>
  );
}

/** The founder's own comment on a task can be edited, and deleted unless it passed a turn (the daemon's rule); null for any other. */
export const ownComment = (i: Pick<ActivityItem, 'comment' | 'turn'>, { mine, task }: { mine: boolean; task?: number }) =>
  mine && task != null && i.comment != null ? { task, comment: i.comment, deletable: !i.turn } : null;

/** A comment as a chat line, headed by its writer and time; whom it went to is an @mention before the text. While the founder's turn
 * passed with it is open, it sits on a soft warm ground marked Waiting for you. */
export function CommentRow({
  i,
  fresh,
  turn,
  quoted,
  onReply,
  onEdited,
  task,
  okTaken,
  verdict,
  summary,
}: {
  /** On the comment that asks to finish the task: what changes for the founder, leading; the note goes under Report from its agent. */
  summary?: Summary;
  /** The founder's comment its agent took as their OK, merge. */
  okTaken?: boolean;
  /** Under the comment that asks to finish the task: the buttons, or the answer. */
  verdict?: ReactNode;
  /** The task it is on; with it, the founder's own comment can be edited and deleted. */
  task?: number;
  i: ActivityItem;
  fresh: string;
  turn: boolean;
  quoted?: string;
  onReply: (comment: number) => void;
  onEdited?: () => void;
}) {
  const me = useMe();
  const nameOf = useNameOf();
  const ready = useContext(ReadyTurn);
  const later = useContext(LaterTurn);
  const word = ready ? 'Ready' : 'Your turn';
  const mine = isPerson(i.who, me);
  const { speaking: spoken } = useReadingOf(`note:${i.comment ?? i.at}`);
  const toYou = !mine && ((!!i.to && isPerson(i.to, me)) || (!!i.turn && isPerson(i.turnTo ?? '', me)));
  // Whom the comment went to: whom the daemon told it to (its readers), never worked out here.
  // A temp reads as its agent, so an agent and its temp told the same comment are one name.
  const dir = useDirectory();
  const told = mine ? [...new Set(toldOf(i, me).map((k) => ownerOf(dir, k)))] : [];
  const to = toYou ? ['you'] : i.to && !mine ? [i.to] : told;
  const [editing, setEditing] = useState(false);
  // What was typed when the daemon refused it: the box opens again on it, so the words are not lost.
  const [refused, setRefused] = useState<string | null>(null);
  const edit = useWrite('task.comment.edit');
  const del = useWrite('task.comment.delete');
  const own = ownComment(i, { mine, task });
  const remove = (e: MouseEvent<HTMLElement>) =>
    own &&
    void confirmAt(e.currentTarget, {
      title: 'Delete this comment?',
      message: told.length ? `${told.map(nameOf).join(', ')} will be told` : undefined,
      confirmText: 'Delete',
      icon: <Trash2 size={14} />,
      danger: true,
      run: () => del.mutateAsync({ task: own.task, comment: own.comment }),
    });
  const save = (text: string) => {
    setEditing(false);
    setRefused(null);
    if (own && text.trim() && text !== i.note) {
      edit.mutateAsync({ task: own.task, comment: own.comment, text }).catch(() => {
        setRefused(text);
        setEditing(true);
      });
    }
  };
  const stopEditing = () => {
    setRefused(null);
    setEditing(false);
  };
  const text = i.to
    ? addressText(i.note, [i.to])
    : told.length
      ? addressText(
          i.note,
          told.flatMap((a) => [a, nameOf(a)]),
        )
      : i.note;
  const lead = to.map((a) => (
    <span key={a} className="mr-1.5 rounded bg-accent/10 px-1 font-normal text-accent">
      @{a === 'you' ? 'You' : nameOf(a)}
    </span>
  ));
  return (
    <div
      data-comment={i.comment}
      data-turn-open={turn ? '' : undefined}
      className={`group relative isolate flex gap-2.5 rounded-md pb-3 ring-warning ring-offset-4 ring-offset-bg transition-shadow duration-500 ${turn ? `-mx-3 mb-3 rounded-lg px-3 pt-2 pb-2 ${later ? '' : 'bg-warning/10'}` : ''}`}
    >
      {/* A new comment lights up over the same box a Waiting for you comment sits on: the face too, 12px out at the sides, 8px above
          and below. Behind the words, over a turn's own ground. */}
      {fresh && (
        <span
          aria-hidden
          className={`pointer-events-none absolute -z-10 rounded-lg ${fresh} ${turn ? 'inset-0' : '-inset-x-3 -top-2 bottom-1'}`}
        />
      )}
      <Face who={i.who} mine={mine} />
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex flex-col rounded-md">
          <span className="flex items-baseline gap-2 text-sm">
            <Name who={i.who} mine={mine} className="font-medium" />
            <time dateTime={i.at} title={clockTime(i.at)} className="text-xs text-muted">
              <Ago at={i.at} />
            </time>
            {i.edited &&
              (onEdited ? (
                <button type="button" onClick={onEdited} className="text-xs text-muted underline decoration-dotted hover:text-fg">
                  edited
                </button>
              ) : (
                <span className="text-xs text-muted">edited</span>
              ))}
            {okTaken && (
              <span className="flex items-center gap-1 text-xs text-success">
                <Check size={12} />
                Approved
              </span>
            )}
            {turn && <TurnWord word={word} />}
            {i.later && !turn && (
              <span className="flex items-center gap-1 text-xs text-warning-text">
                <Clock size={12} />
                Later
              </span>
            )}
          </span>
          {i.replyTo != null && <Reference text={quoted} onClick={() => showComment(i.replyTo!)} />}
          {editing ? (
            <EditBox text={refused ?? i.note} onSave={save} onCancel={stopEditing} />
          ) : (
            <div className="flex min-w-0 flex-col gap-1">
              {summary && <SummaryLines summary={summary} lead={lead} />}
              <TaskQuotable on={!mine}>
                {summary ? (
                  <AgentNotes who={i.who}>
                    <Markdown text={text} author={i.who} pictures={i.files} />
                  </AgentNotes>
                ) : (
                  <Markdown text={text} lead={lead} author={i.who} pictures={i.files} />
                )}
              </TaskQuotable>
            </div>
          )}
          {i.images && i.images.length > 0 && (
            <div className="mt-2">
              <MessageImages images={i.images} small={turn && ready} />
            </div>
          )}
          {i.page && (
            <div className="mt-2 flex">
              <OpenPage agent={i.page.agent} />
            </div>
          )}
          <ReadBy readers={i.readers} />
          {verdict && <div className="mt-3 border-t border-border pt-3">{verdict}</div>}
        </div>
        <div
          className={`absolute ${turn ? 'top-1.5 right-3' : 'top-0 right-0'} flex items-center gap-1.5 text-xs text-muted transition-opacity group-hover:opacity-100 focus-within:opacity-100 ${spoken ? 'opacity-100' : 'opacity-0'}`}
        >
          <Actions
            text={i.note}
            onQuote={() => i.comment != null && onReply(i.comment)}
            listen={mine ? undefined : { id: `note:${i.comment ?? i.at}`, who: i.who }}
          />
          {own && (
            <IconButton className="size-6!" label="Edit" onClick={() => setEditing(true)}>
              <Pencil size={14} />
            </IconButton>
          )}
          {own?.deletable && (
            <IconButton className="size-6!" label="Delete" onClick={remove}>
              <Trash2 size={14} />
            </IconButton>
          )}
        </div>
      </div>
    </div>
  );
}

/** A comment's text, edited in place: Enter saves, Shift+Enter breaks the line, Esc cancels. */
function EditBox({ text, onSave, onCancel }: { text: string; onSave: (text: string) => void; onCancel: () => void }) {
  const [draft, setDraft] = useState(text);
  const nothing = !draft.trim() || draft === text;
  // The buttons, a disabled one too, keep the textarea's focus on press, so its blur does not cancel first.
  const keep = (e: React.MouseEvent) => e.preventDefault();
  const saveOrCancelOnKey = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Escape') onCancel();
    else if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      if (!nothing) onSave(draft);
    }
  };
  return (
    <div className="relative mt-1">
      <textarea
        autoFocus
        {...{ [OWN_SEND]: '' }}
        aria-label="Edit comment"
        // eslint-disable-next-line kept/use-kept -- saved or dropped on blur, so leaving the tab leaves nothing unsaved
        value={draft}
        rows={Math.min(8, draft.split('\n').length + 1)}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={onCancel}
        onKeyDown={saveOrCancelOnKey}
        className="w-full resize-none rounded-md border border-border bg-bg px-2 pt-1 pb-10 text-sm outline-none focus:border-accent"
      />
      <div className="absolute right-2 bottom-2.5 flex gap-2" onMouseDown={keep}>
        <Button size="sm" onClick={onCancel}>
          Cancel
        </Button>
        <Button size="sm" variant="primary" icon={<Check />} disabled={nothing} onClick={() => onSave(draft)}>
          Save
        </Button>
      </div>
    </div>
  );
}

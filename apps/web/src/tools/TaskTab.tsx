import { RunAsk } from '#src/chat/RunAsk.tsx';
import { ResultCommit } from '#src/tools/ResultCommit.tsx';
import { outsideBlockers } from '#src/tools/subtasks.ts';
import { useLeaseWaits } from '#src/tools/leaseWait.ts';
import { LeaseChip } from '#src/tools/LeaseChip.tsx';
import { activityOf, askRowOf, foundersTurn, isPerson, taskOutcome, turnChain, type ActivityItem } from '@handline/app-core';
import { useNameOf, useRead, useTaskHistory, useTaskSeen } from '@handline/app-data';
import { CommentRow, EventRow, ReadyTurn, type Turn } from '#src/tools/TaskEvents.tsx';
import { useMe } from '@handline/app-react';
import { Hourglass, Play } from 'lucide-react';
import { Verbs } from '#src/tools/TaskVerbs.tsx';
import { look, TaskState, type Lookable } from '#src/ui/taskLook.tsx';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { JumpDown } from '#src/ui/JumpDown.tsx';
import { ago } from '#src/format/time.ts';
import { TaskAlongside } from '#src/tools/TaskAlongside.tsx';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Linked, Markdown } from '#src/ui/Markdown.tsx';
import { MarkReply } from '#src/chat/MessageImages.tsx';
import { useDraft } from '#src/chat/drafts.ts';
import { Fields } from '#src/tools/TaskFields.tsx';
import { TaskPull } from '#src/tools/TaskPull.tsx';
import { GO_TURN, goToTurn, openTurnRow, takeTyping, toBottom, type OpenTurn } from '#src/tools/TaskTurn.ts';
import { showHistory } from '#src/tools/TaskDiff.tsx';
import { CommentBox, type Reply } from '#src/tools/TaskComment.tsx';
import { ChangeSize } from '#src/tools/TaskCode.tsx';
import { PlanStrip } from '#src/tools/PlanStrip.tsx';
import { storyChat } from '#src/tools/Story.tsx';
import { DraftRun } from '#src/tools/RunPlan.tsx';
import { Verdict } from '#src/tools/Verdict.tsx';
import { Result } from '#src/tools/Review.tsx';
import { ReadyCard } from '#src/tools/ReadyCard.tsx';
import { useAttachments } from '#src/chat/attachments.tsx';
import { FileDropArea } from '#src/ui/fileDrop.tsx';
import { Page } from '#src/ui/Page.tsx';
import { Clamped } from '#src/ui/Clamped.tsx';
import { SHARP_TOP } from '#src/ui/Disclosure.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { keptScroll } from '#src/ui/keptScroll.ts';
import { useTabState } from '#src/persist/tabState.ts';

const CLOSED = ['done', 'discarded'];

/** One task, opened from a T-number: its face as in the chat, a line of facts, why it waits, the brief, sub-tasks and result, then
 * its activity (comments and changes in one list) and a box to comment in, the chat's own. */
export function TaskTab({ id }: { id: number }) {
  const q = useRead('task.get', { task: id });
  const leases = useLeaseWaits();
  const me = useMe();
  const nameOf = useNameOf();
  useTaskSeen(id);
  const scroller = useRef<HTMLDivElement>(null);
  // The comment the box below answers, picked by Reply or a comment's Reference.
  const [replyTo, setReplyTo] = useTabState<Reply | null>('reply', null);
  // Files dropped anywhere on the task go with the next comment, as in the chat.
  const attach = useAttachments(`task:${id}`);
  const [draft, setDraft] = useDraft(`task:${id}`);
  // Opens at the top; only a reference that names the turn (a request-list click's mark) goes there, and a GO_TURN to an open tab again.
  const loaded = !!q.data;
  // Bumped when Answer in task asks the comment box to take the keys: as the tab opens, or later through GO_TURN.
  const [typing, setTyping] = useState(() => (takeTyping(id) ? 1 : 0));
  useEffect(() => {
    if (!loaded) return;
    const marked = keptScroll.take(`turn:${id}`);
    if (!marked) return;
    const at = setTimeout(() => goToTurn(id), 100);
    return () => clearTimeout(at);
  }, [loaded, id]);
  useEffect(() => {
    const on = (e: Event) => {
      if ((e as CustomEvent<number>).detail !== id) return;
      keptScroll.take(`turn:${id}`);
      if (takeTyping(id)) setTyping((n) => n + 1);
      goToTurn(id);
    };
    window.addEventListener(GO_TURN, on);
    return () => window.removeEventListener(GO_TURN, on);
  }, [id]);
  const t = q.data;
  if (q.isError) return <p className="m-auto text-sm text-danger">T{id} did not load.</p>;
  if (!t) return <TaskLoading id={id} />;
  // In line for a machine resource: the line says which and who has it, in place of the daemon's gate task it waits on.
  const lease = leases.get(t.id) ?? null;
  const blockers = outsideBlockers(t).filter((b) => !(lease && b.owner === 'gate'));
  const open = !CLOSED.includes(t.state);
  const s = look(t);
  // Blockers have their own rows: "blocked by T<n>" over them would name each twice.
  const why = lease ? null : t.blockers.length ? null : (t.waiting?.text ?? t.block_reason ?? t.hold_reason);
  const mine = open && foundersTurn(t, me);
  const chain = turnChain(t, me, nameOf);
  const turn = t.turns?.at(-1);
  const items = activityOf(t.comments, t.timeline, me, nameOf);
  const askRow = askRowOf(items, t.review?.comment);
  const activity = (bare = false) => (
    <Activity
      bare={bare}
      task={t.id}
      open={mine ? openTurnRow(t, me) : undefined}
      turn={turn}
      onReply={(id) => setReplyTo(t.comments.find((m) => m.id === id) ?? null)}
      items={items}
      okFrom={t.review?.ok_from}
      verdict={
        askRow && t.review
          ? {
              row: askRow,
              node: <ReadyCard t={t} review={t.review} pictures={askRow.kind !== 'comment'} />,
            }
          : undefined
      }
    />
  );
  const box = (
    <CommentBox
      t={t}
      reply={replyTo}
      typing={typing}
      onDrop={() => setReplyTo(null)}
      attach={attach}
      draft={draft}
      setDraft={setDraft}
      onSent={() => toBottom(id)}
    />
  );
  return (
    <FileDropArea take={attach.add} className="flex min-h-0 min-w-0 flex-1 flex-col">
      <MarkReply.Provider value={{ marked: attach.marked, label: 'Add to comment' }}>
        {/* The title line above the scroll area, the comment box below it: the page scrolls between them. */}
        <Page className="flex shrink-0 items-start gap-3 pt-4 pb-2 text-base text-fg">
          <h1 className="min-w-0 flex-1 text-lg font-semibold">
            {/* The state said once, in the title's first line: its mark and its word on its colour; the title wraps after it. */}
            <span
              className={`mr-2 inline-flex h-6 items-center gap-1 rounded-md px-2 align-middle text-xs font-medium text-accent-fg ${s.tone}`}
            >
              <s.icon size={12} strokeWidth={3} />
              {s.word}
            </span>
            <span className="mr-1.5 font-normal text-muted">T{t.id}</span>
            <span className={t.state === 'discarded' ? 'text-muted line-through' : ''}>{t.title}</span>
          </h1>
          {t.state === 'draft' && <DraftRun t={t} />}
          <Verbs id={t.id} open={open} state={t.state} />
        </Page>
        <div className="relative flex min-h-0 flex-1 flex-col">
          <ScrollFade box={scroller} keep={`task:${id}`} data-task-scroll={id} className={`min-h-0 flex-1 ${SHARP_TOP}`}>
            <Page className="flex flex-col gap-6 pt-2 pb-4 text-base text-fg">
              <header className="flex flex-col gap-3">
                <ChangeSize task={t.id} />
                <p className="text-xs text-muted">
                  Reports to {isPerson(t.asker, me) ? 'you' : nameOf(t.asker)} · <span title={t.created}>created {ago(t.created)}</span>
                  {open && chain && <> · {chain}</>}
                  {t.done && (
                    <>
                      {' '}
                      · <span title={t.done}>closed {ago(t.done)}</span>
                    </>
                  )}
                  {t.parent && (
                    <>
                      {' '}
                      · under <TaskLink id={t.parent} title={t.parent_title ?? undefined} />
                    </>
                  )}
                </p>
                <TaskAlongside task={t.id} holder={t.to ?? undefined} open={open} />
                <Fields t={t} open={open} />
                <TaskPull t={t} />
                {/* The founder's turn is its row in Activity; up here only why the task waits on someone else. */}
                {/* A draft only the founder can run says so, as a turn of his would. */}
                {t.state === 'draft' && t.status?.text && (
                  <p className="flex items-start gap-2 text-sm text-accent">
                    <Play size={14} className="mt-0.5 shrink-0" />
                    <Linked text={t.status.text} />
                  </p>
                )}
                {open && !mine && lease && (
                  <p className="text-sm text-muted">
                    <LeaseChip wait={lease} task={t.id} />
                  </p>
                )}
                {open && !mine && why && (
                  <p className="flex items-start gap-2 text-sm text-muted">
                    <Hourglass size={14} className="mt-0.5 shrink-0" />
                    <Linked text={why} />
                  </p>
                )}
                {open &&
                  blockers.map((b, i) => (
                    <p key={b.task} className={`flex min-w-0 items-center gap-2 text-sm ${i > 0 ? 'pl-6' : ''}`}>
                      {i === 0 && <Hourglass size={14} className="shrink-0 text-muted" />}
                      <span className="shrink-0 whitespace-nowrap text-muted">Waiting on</span>
                      <TaskLink id={b.task} title={b.title} state={b} />
                    </p>
                  ))}
              </header>
              {t.body && (
                <Flash text={t.body}>
                  <Clamped>
                    <Markdown text={t.body} />
                  </Clamped>
                </Flash>
              )}
              {t.state === 'draft' && t.plan && (
                <Section title="Plan">
                  <Clamped>
                    <Markdown text={t.plan.text} />
                  </Clamped>
                </Section>
              )}
              {t.subtasks.length > 0 && <PlanStrip t={t} />}
              {t.review
                ? !askRow && (
                    <Section title="Result">
                      <Result t={t} review={t.review} />
                      <Verdict t={t} />
                    </Section>
                  )
                : t.evidence && (
                    <Section title="Result">
                      <ResultCommit task={t.id} evidence={t.evidence} title={t.title} />
                      {taskOutcome(t.evidence, t.title).sha !== t.evidence.trim() && (
                        <Flash text={t.evidence}>
                          <Markdown text={t.evidence} />
                        </Flash>
                      )}
                    </Section>
                  )}
              {activity()}
            </Page>
          </ScrollFade>
          <JumpDown box={scroller} />
        </div>
        {box}
      </MarkReply.Provider>
    </FileDropArea>
  );
}

/** A sub-task's comments as a chat, beside it in the Plan tab. */
export function TaskChat({ id }: { id: number }) {
  const t = useRead('task.get', { task: id }).data;
  const me = useMe();
  const nameOf = useNameOf();
  const [replyTo, setReplyTo] = useTabState<Reply | null>(`reply:${id}`, null);
  const attach = useAttachments(`task:${id}`);
  const [draft, setDraft] = useDraft(`task:${id}`);
  if (!t) return <TaskLoading id={id} />;
  const items = activityOf(t.comments, t.timeline, me, nameOf);
  const mine = !CLOSED.includes(t.state) && foundersTurn(t, me);
  return (
    <FileDropArea take={attach.add} className="flex min-h-0 min-w-0 flex-1 flex-col">
      <ReadyTurn.Provider value={!!t.review?.ready}>
        <MarkReply.Provider value={{ marked: attach.marked, label: 'Add to comment' }}>
          {storyChat(
            !items.length ? (
              <p className="text-sm text-muted">No comments yet.</p>
            ) : (
              <Activity
                bare
                task={t.id}
                open={mine ? openTurnRow(t, me) : undefined}
                turn={t.turns?.at(-1)}
                onReply={(m) => setReplyTo(t.comments.find((x) => x.id === m) ?? null)}
                items={items}
                okFrom={t.review?.ok_from}
              />
            ),
            <CommentBox
              t={t}
              reply={replyTo}
              onDrop={() => setReplyTo(null)}
              attach={attach}
              draft={draft}
              setDraft={setDraft}
              onSent={() => toBottom(id)}
            />,
            id,
          )}
        </MarkReply.Provider>
      </ReadyTurn.Provider>
    </FileDropArea>
  );
}

/** Words that flash when they change after the task opened; drawn again for each change so each one flashes. */
function Flash({ text, children }: { text: string; children: ReactNode }) {
  const [first] = useState(text);
  return (
    <div key={text} className={`rounded-md ${text === first ? '' : 'just-changed'}`}>
      {children}
    </div>
  );
}

function Section({ title, children }: { title: string | null; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-2">
      {title && <h2 className="text-sm font-semibold text-muted">{title}</h2>}
      {children}
    </section>
  );
}

/** A task by its number and title, its state pill first when given; a click opens it. */
function TaskLink({ id, title, state }: { id: number; title?: string; state?: Lookable }) {
  return (
    <button type="button" {...useOpenable(taskOf(id))} className="min-w-0 truncate rounded-sm text-left hover:bg-hover/30">
      {state && <TaskState t={state} />}
      <span className="text-accent">T{id}</span>
      {title && <span className="ml-1 text-fg">{title}</span>}
    </button>
  );
}

/** A line's key: a comment by its number and words, so an edit draws it again; an event by its time and words. */
const keyOf = (i: ActivityItem) => (i.kind === 'comment' ? `c${i.comment}:${i.note}` : `e${i.at}${i.line}`);

/** Comments and changes in one list, oldest first, all shown; the page opens at the newest. */
function Activity({
  task,
  items,
  open,
  turn,
  onReply,
  bare,
  okFrom,
  verdict,
}: {
  /** The row that asks to finish the task, and what stands under it. */
  verdict?: { row: ActivityItem; node: ReactNode };
  /** No Activity heading: the story's chat is only this. */
  bare?: boolean;
  task: number;
  /** The founder's comment its agent took as their OK, merge. */
  okFrom?: number;
  items: ActivityItem[];
  open?: OpenTurn;
  turn?: Turn;
  onReply: (comment: number) => void;
}) {
  // The texts an edited comment had: its history rows. Its 'edited' mark opens them in a window.
  const rows = useTaskHistory(task).data?.rows;
  const earlierOf = (comment?: number | null) =>
    (rows ?? []).filter((r) => r.field === 'comment' && r.comment === comment && r.was && r.now).sort((a, b) => a.at.localeCompare(b.at));
  // What was there when the task opened just shows; a comment or event that comes later, or a comment's new words, flash.
  const [first] = useState(() => new Set(items.map(keyOf)));
  const fresh = (i: ActivityItem) => (first.has(keyOf(i)) ? '' : 'just-changed');
  const me = useMe();
  const isOpen = (i: ActivityItem) =>
    !!open && i.turn === 'push' && ('comment' in open ? i.comment === open.comment : i.at === open.at) && isPerson(i.turnTo ?? '', me);
  if (!items.length) return null;
  return (
    <Section title={bare ? null : 'Activity'}>
      <div className="flex flex-col">
        {items.map((i) =>
          i.kind === 'run' && i.proposal ? (
            <RunAsk key={keyOf(i)} p={i.proposal} who={i.who} at={i.at} />
          ) : i.kind === 'comment' ? (
            <CommentRow
              key={keyOf(i)}
              i={i}
              fresh={fresh(i)}
              turn={isOpen(i)}
              quoted={i.replyTo != null ? (items.find((r) => r.comment === i.replyTo)?.note ?? '(deleted)') : undefined}
              onReply={onReply}
              task={task}
              okTaken={okFrom != null && i.comment === okFrom}
              verdict={verdict?.row === i ? verdict.node : undefined}
              onEdited={
                i.comment != null && earlierOf(i.comment).length
                  ? () =>
                      showHistory('Versions of this comment', [
                        { text: earlierOf(i.comment)[0].was, at: i.at, by: i.who },
                        ...earlierOf(i.comment).map((r) => ({ text: r.now, at: r.at, by: r.by })),
                      ])
                  : undefined
              }
            />
          ) : (
            <EventRow
              key={keyOf(i)}
              i={i}
              fresh={fresh(i)}
              turn={isOpen(i) ? turn : undefined}
              verdict={verdict?.row === i ? verdict.node : undefined}
            />
          ),
        )}
      </div>
    </Section>
  );
}

/** The task page drawn empty while it loads, in its own layout: the state and title, the line under it, the field rows, the body and the
 * comment box. */
function TaskLoading({ id }: { id: number }) {
  const bar = 'rounded-sm bg-border';
  return (
    <div aria-busy="true" aria-label={`Loading T${id}`} className="flex min-h-0 flex-1 animate-pulse flex-col motion-reduce:animate-none">
      <Page className="flex flex-1 flex-col gap-6 py-4">
        <header className="flex flex-col gap-3">
          <div className="flex h-7 items-center gap-2">
            <span className="h-6 w-16 rounded-md bg-border" />
            <span className="text-lg text-muted">T{id}</span>
            <span className={`h-5 w-1/3 ${bar}`} />
          </div>
          <span className={`h-3 w-44 ${bar}`} />
          {[28, 12, 8].map((w) => (
            <div key={w} className="flex h-6 items-center gap-2.5">
              <span className="size-4 rounded-sm bg-border" />
              <span className={`h-3 w-20 ${bar}`} />
              <span className={`ml-8 h-3 ${bar}`} style={{ width: `${w * 4}px` }} />
            </div>
          ))}
        </header>
        <div className="flex flex-col gap-2.5">
          {[90, 80, 45].map((w) => (
            <span key={w} className={`h-3 ${bar}`} style={{ width: `${w}%` }} />
          ))}
        </div>
      </Page>
      <Page className="pb-4">
        <div className="h-18 rounded-lg border border-border" />
      </Page>
    </div>
  );
}

import { sendOfTask } from '@handline/app-core/tasks';
import { useBoxHand } from '#src/tools/boxNote.ts';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { ResultCommit } from '#src/tools/ResultCommit.tsx';
import { outsideBlockers } from '#src/tools/subtasks.ts';
import { LeaseChip } from '#src/tools/LeaseChip.tsx';
import { isPerson, agoOrDate, type LaterAt, laterWhen } from '@handline/app-core/shared';
import {
  activityOf,
  askRowOf,
  foundersTurn,
  pendingVerdictRow,
  taskOutcome,
  turnChain,
  type TaskReply,
  withOpenTurn,
  waitCause,
} from '@handline/app-core/tasks';
import {
  progressMark,
  progressWork,
  useLeaseWaits,
  useNameOf,
  usePendingVerdicts,
  useRead,
  useRequests,
  useTaskSeen,
  useDraft,
  useSentTask,
} from '@handline/app-data';
import { LaterTurn } from '#src/tools/TaskEvents.tsx';
import { useMe, useNow } from '@handline/app-react';
import { Clock, Play } from 'lucide-react';
import { WaitingLine } from '#src/tools/WaitingLine.tsx';
import { WorkLines } from '#src/tools/WorkLines.tsx';
import { waitedIds, waitingLine } from '#src/ui/waitWords.ts';
import { TaskNumber } from '#src/tools/TaskNumber.tsx';
import { Verbs } from '#src/tools/TaskVerbs.tsx';
import { useTaskLater } from '#src/requests/taskLater.ts';
import { look, STATE, TaskState, type Lookable } from '#src/ui/taskLook.tsx';
import { useRef, useState, type ReactNode } from 'react';
import { JumpDown } from '#src/ui/JumpDown.tsx';
import { TaskAlongside, useSeat } from '#src/tools/TaskAlongside.tsx';
import { TaskFiles } from '#src/tools/TaskFiles.tsx';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Linked, Markdown } from '#src/ui/Markdown.tsx';
import { MarkReply } from '#src/chat/MessageImages.tsx';
import { FieldList, Fields, WaitingOn } from '#src/tools/TaskFields.tsx';
import { StartNow } from '#src/tools/StartNow.tsx';
import { CauseBar, useCause } from '#src/tools/CauseBar.tsx';
import { TaskPull } from '#src/tools/TaskPull.tsx';
import { toBottom } from '#src/tools/TaskTurn.ts';
import { useKeepEnd } from '#src/tools/useKeepEnd.ts';
import { useTurnJumps } from '#src/tools/turnJumps.ts';
import { CommentBox } from '#src/tools/TaskComment.tsx';
import { TaskScreen } from '#src/tools/TaskScreen.tsx';
import { ChangeSize } from '#src/tools/TaskCode.tsx';
import { PlanStrip } from '#src/tools/PlanStrip.tsx';
import { TaskActivity } from '#src/tools/TaskActivity.tsx';
import { Section } from '#src/tools/TaskSection.tsx';
import { CoversOfParent } from '#src/tools/coversWord.tsx';
import { QuoteTo, TaskQuotable, useTaskQuote } from '#src/tools/taskQuote.tsx';
import { DraftRun } from '#src/tools/RunPlan.tsx';
import { Verdict } from '#src/tools/Verdict.tsx';
import { Result } from '#src/tools/Review.tsx';
import { ReadyCard } from '#src/tools/ReadyCard.tsx';
import { useAttachments } from '#src/chat/attachments.tsx';
import { FileDropArea } from '#src/ui/fileDrop.tsx';
import { Page } from '#src/ui/Page.tsx';
import { TaskLoading } from '#src/tools/TaskLoading.tsx';
import { Clamped } from '#src/ui/Clamped.tsx';
import { SHARP_TOP } from '#src/ui/Disclosure.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { useKept } from '@handline/app-react';
import { Appearing } from '#src/ui/Grow.tsx';

const CLOSED = ['done', 'discarded'];

/** One task, opened from a T-number: its face as in the chat, a line of facts, why it waits, the brief, sub-tasks and result, then
 * its activity (comments and changes in one list) and a box to comment in, the chat's own. As Requests' detail (`request`), the
 * question asked takes the place of the facts, which the task page keeps. */
export function TaskTab(props: TaskProps) {
  return (
    <TaskFiles id={props.id}>
      <TaskPage {...props} />
    </TaskFiles>
  );
}

type TaskProps = {
  id: number;
  request?: { ask: string | null };
  /** A way back, first in the title line. */
  back?: ReactNode;
};

function TaskPage({ id, request, back }: TaskProps) {
  const q = useRead('task.get', { task: id });
  const leases = useLeaseWaits();
  const seat = useSeat(q.data?.to ?? undefined);
  const me = useMe();
  const now = useNow(60_000);
  const nameOf = useNameOf();
  const given = usePendingVerdicts().get(id);
  const putOff = useTaskLater(id);
  const inProgress = useRequests().inProgress;
  useTaskSeen(id);
  const scroller = useRef<HTMLDivElement>(null);
  // The comment the box below answers, picked by Reply or a comment's Reference.
  const [replyTo, setReplyTo] = useKept<TaskReply | null>('reply', null);
  // Files dropped anywhere on the task go with the next comment, as in the chat.
  const attach = useAttachments(`task:${id}`);
  const [draft, setDraft] = useDraft(`task:${id}`);
  const { hand } = useBoxHand(q.data);
  const { quote, quoted } = useTaskQuote(setDraft);
  // Opens at the top; only a reference that names the turn (a request-list click's mark) goes there, and a GO_TURN to an open tab again.
  const loaded = !!q.data;
  const typing = useTurnJumps(loaded, id);
  useKeepEnd(scroller, loaded);
  const t = q.data;
  const sentTask = useSentTask(t);
  const cause = useCause(t, !!t && foundersTurn(t, me));
  if (q.isError)
    return <LoadFailed what={`T${id}`} retry={q.refetch} error={q.error} busy={q.isFetching} layout="page" className="m-auto" />;
  if (!t) return <TaskLoading id={id} />;
  // In line for a machine resource: the line says which and who has it, in place of the daemon's gate task it waits on.
  const lease = leases.get(t.id) ?? null;
  const blockers = outsideBlockers(t).filter((b) => !(lease && b.owner === 'gate'));
  const open = !CLOSED.includes(t.state);
  // Blockers have their own rows: "blocked by T<n>" over them would name each twice.
  // A waiting task that was sent to a device says so on its Runs on row instead.
  const sentOn = !!sendOfTask(sentTask ?? t);
  const why = lease || sentOn || t.blockers.length ? null : (t.waiting?.text ?? t.block_reason ?? t.hold_reason ?? seat?.waits);
  const mine = open && foundersTurn(t, me);
  const later = mine ? putOff : null;
  // A request with work given out says the state of all of it, as its row in progress does.
  const row = mine ? undefined : inProgress.find((r) => r.task === t.id && progressMark(r));
  const mark = row && progressMark(row);
  const work = row ? progressWork(row, nameOf) : [];
  const s = later?.state ? { ...STATE.queued, icon: Clock, word: later.state } : mark ? STATE[mark] : look(t, me);
  // The founder's turn is its row in Activity; here only what else the task waits on.
  const waits = open
    ? [
        !mine && lease && (
          <span key="lease" className="flex min-h-7 items-center text-muted">
            <LeaseChip wait={lease} task={t.id} />
          </span>
        ),
        !mine && why && !cause.bar && (
          <span key="why" className="flex min-h-7 flex-wrap items-center gap-x-3 gap-y-1 break-words text-fg">
            <span>{cause.behind ? <StartsAfter task={cause.behind} /> : <Linked text={waitCause(why)} />}</span>
            <StartNow task={t} />
          </span>
        ),
        ...blockers.map((b) => (
          <span key={b.task} className="flex h-7 min-w-0 items-center">
            <TaskLink id={b.task} title={b.title} state={b} />
          </span>
        )),
      ].filter(Boolean)
    : [];
  const chain = turnChain(t, me, nameOf);
  const turn = t.turns?.at(-1);
  const laterWord = t.waiting?.on === 'later' && t.waiting.later ? `Later · ${laterWhen(t.waiting.later as LaterAt, now)}` : null;
  const listed = activityOf({ comments: t.comments, timeline: t.timeline, me, nameOf });
  const { items: read, open: openRow } = mine ? withOpenTurn(listed, t, { me, nameOf }) : { items: listed, open: undefined };
  // An answer pressed shows as the newest row at once, until the task as read has it.
  const pending = pendingVerdictRow(t, { me, nameOf, given });
  const items = pending ? [...read, pending] : read;
  const askRow = askRowOf(items, t.review?.comment);
  const activity = (bare = false) => (
    <TaskActivity
      bare={bare}
      task={t.id}
      open={openRow}
      turn={turn}
      onReply={(id) => setReplyTo(structuredClone(t.comments.find((comment) => comment.id === id) ?? null))}
      items={items}
      okFrom={t.review?.ok_from}
      verdict={
        askRow && t.review
          ? {
              row: askRow,
              node: <ReadyCard t={t} review={t.review} pictures={askRow.kind !== 'comment'} />,
              summary: t.review.summary,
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
      quoted={quoted}
      setReply={setReplyTo}
      attach={attach}
      draft={draft}
      setDraft={setDraft}
      hand={hand}
      onSent={() => toBottom(id)}
    />
  );
  // The state said once, in the title's first line: its mark and its word on its colour; the title wraps after it.
  // A verdict takes the line above the title, so the title keeps the full width.
  const stack = Boolean(back) || Boolean(t.review);
  // A task that waits on others says so as its request row does, naming the first task it waits on.
  const waited = waitedIds(open && !mine && !row ? waitingLine(t) : null);
  const stateMark = (
    <span className={`mr-2 inline-flex h-6 items-center gap-1 rounded-md px-2 align-middle text-xs font-medium ${s.tone}`}>
      <s.icon size={12} strokeWidth={3} />
      {s.word}
    </span>
  );
  return (
    <FileDropArea take={attach.add} className="flex min-h-0 min-w-0 flex-1 flex-col">
      <MarkReply.Provider value={{ marked: attach.marked, label: 'Add to comment' }}>
        <QuoteTo.Provider value={quote}>
          {/* The title line above the scroll area, the comment box below it: the page scrolls between them. */}
          {/* Narrow (a way back, or a pane under 40rem): the state, back and buttons share one line and the title has the next to itself, two lines at most. */}
          <div className="@container shrink-0">
            <Page
              className={`flex gap-3 pt-4 pb-2 text-base text-fg ${stack ? 'flex-wrap items-center' : 'flex-wrap items-center @[40rem]:flex-nowrap @[40rem]:items-start'}`}
            >
              <span className={`-ml-2 flex items-center gap-1 ${stack ? '' : '@[40rem]:hidden'}`}>
                {back}
                {stateMark}
              </span>
              <h1
                title={t.title}
                className={`-ml-1 min-w-0 pl-1 text-lg font-semibold ${back ? 'order-last line-clamp-2 basis-full' : stack ? 'order-last line-clamp-2 basis-full @[40rem]:line-clamp-none' : 'order-last line-clamp-2 basis-full @[40rem]:order-none @[40rem]:line-clamp-none @[40rem]:flex-1 @[40rem]:basis-auto'}`}
              >
                {!stack && <span className="hidden @[40rem]:inline">{stateMark}</span>}
                <TaskNumber id={t.id} />
                <span className={t.state === 'discarded' ? 'text-muted line-through' : ''}>{t.title}</span>
              </h1>
              <span className={`flex-1 ${stack ? '' : '@[40rem]:hidden'}`} />
              {t.state === 'draft' && <DraftRun t={t} asked={mine} />}
              {/* In the title line, so the answer is in view however long the result is. */}
              {t.review && <Verdict t={t} bare oneLine />}
              <Verbs id={t.id} isRequest={t.request === t.id} open={open} state={t.state} later={later} />
            </Page>
            <Appearing key={t.id}>
              {work.length > 0 && (
                <Page>
                  <WorkLines work={work} />
                </Page>
              )}
              {waited.length > 0 && waits.length === 0 && (
                <Page>
                  <WaitingLine first={waited[0]} />
                </Page>
              )}
            </Appearing>
          </div>
          <div className="relative flex min-h-0 flex-1 flex-col">
            <ScrollFade box={scroller} keep={`task:${id}`} data-task-scroll={id} className={`min-h-0 flex-1 ${SHARP_TOP}`}>
              <Page className="flex flex-col gap-6 pt-2 pb-4 text-base text-fg">
                <header className="flex flex-col gap-3">
                  {cause.bar && <CauseBar t={t} bar={cause.bar} />}
                  <ChangeSize task={t.id} />
                  {/* A task in his turn shows its own body here: the comment that asks him is once, in the activity. */}
                  {request?.ask && !mine && <Markdown text={request.ask} />}
                  {!request && (
                    <p className="text-xs text-muted">
                      Reports to {isPerson(t.asker, me) ? 'you' : nameOf(t.asker)} ·{' '}
                      <span title={t.created}>created {agoOrDate(t.created)}</span>
                      {open && chain && <> · {chain}</>}
                      {t.done && (
                        <>
                          {' '}
                          · <span title={t.done}>closed {agoOrDate(t.done)}</span>
                        </>
                      )}
                      {t.parent && (
                        <>
                          {' '}
                          · under <TaskLink id={t.parent} title={t.parent_title ?? undefined} />
                          <CoversOfParent task={t.id} parent={t.parent} />
                        </>
                      )}
                    </p>
                  )}
                  <div className="flex flex-col gap-0.5 empty:hidden">
                    {!request && <Fields t={t} open={open} seat={seat} waits={waits} barred={!!cause.bar} />}
                    {/* A request in progress says what it waits on in its own lines. */}
                    {request && !row && waits.length > 0 && (
                      <FieldList>
                        <WaitingOn waits={waits} />
                      </FieldList>
                    )}
                    {seat && <TaskAlongside key={seat.key} task={t.id} seat={seat} open={open} />}
                  </div>
                  <TaskPull t={t} />
                  {/* A draft only the founder can run says so, as a turn of his would. */}
                  {t.state === 'draft' && t.status?.text && (
                    <p className="flex items-start gap-2 text-sm text-accent">
                      <Play size={14} className="mt-0.5 shrink-0" />
                      <Linked text={t.status.text} />
                    </p>
                  )}
                </header>
                {t.body && (
                  <Flash text={t.body}>
                    <Clamped>
                      <TaskQuotable>
                        <Markdown text={t.body} />
                      </TaskQuotable>
                    </Clamped>
                  </Flash>
                )}
                {t.subtasks.length > 0 && <PlanStrip t={t} waited={waited} work={work} />}
                {t.review
                  ? !askRow && (
                      <Section title="Result">
                        <Result t={t} review={t.review} />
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
                <LaterTurn.Provider value={laterWord}>{activity()}</LaterTurn.Provider>
              </Page>
            </ScrollFade>
            <JumpDown box={scroller} aim={TURN_AIM} />
          </div>
          <TaskScreen agent={t.acting ?? t.to} />
          {box}
        </QuoteTo.Provider>
      </MarkReply.Provider>
    </FileDropArea>
  );
}

const TURN_AIM = { selector: '[data-turn-open]', label: 'Your turn' };

/** Words that flash when they change after the task opened; drawn again for each change so each one flashes. */
function Flash({ text, children }: { text: string; children: ReactNode }) {
  const [first] = useState(text);
  return (
    <div key={text} className={`rounded-md ${text === first ? '' : 'just-changed'}`}>
      {children}
    </div>
  );
}

function StartsAfter({ task }: { task: number }) {
  return (
    <>
      Starts after <TaskLink id={task} />
    </>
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

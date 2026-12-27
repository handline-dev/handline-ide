import { useBoxHand } from '#src/tools/boxNote.ts';
import { RunAsk } from '#src/chat/RunAsk.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { ResultCommit } from '#src/tools/ResultCommit.tsx';
import { filesAgent, outsideBlockers } from '#src/tools/subtasks.ts';
import { LeaseChip } from '#src/tools/LeaseChip.tsx';
import { isPerson, agoOrDate, type LaterAt, laterWhen } from '@handline/app-core/shared';
import {
  activityOf,
  askRowOf,
  foundersTurn,
  pendingVerdictRow,
  taskOutcome,
  turnChain,
  type ActivityItem,
  type TaskReply,
  withOpenTurn,
} from '@handline/app-core/tasks';
import { useLeaseWaits, useNameOf, usePendingVerdicts, useRead, useTaskHistory, useTaskSeen, useDraft } from '@handline/app-data';
import { CommentRow, EventRow, LaterTurn, type Turn } from '#src/tools/TaskEvents.tsx';
import { useMe, useNow } from '@handline/app-react';
import { Clock, Play } from 'lucide-react';
import { WaitingLine } from '#src/tools/WaitingLine.tsx';
import { waitedIds, waitingLine } from '#src/ui/waitWords.ts';
import { TaskNumber } from '#src/tools/TaskNumber.tsx';
import { Verbs } from '#src/tools/TaskVerbs.tsx';
import { useTaskLater } from '#src/requests/taskLater.ts';
import { look, STATE, TaskState, type Lookable } from '#src/ui/taskLook.tsx';
import { useRef, useState, type ReactNode } from 'react';
import { JumpDown } from '#src/ui/JumpDown.tsx';
import { TaskAlongside, useSeat } from '#src/tools/TaskAlongside.tsx';
import { FilesOf, useOpenTab } from '#src/layout/openTab.tsx';
import { useWebTabBeside } from '#src/chat/WebBeside.tsx';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Linked, Markdown } from '#src/ui/Markdown.tsx';
import { MarkReply } from '#src/chat/MessageImages.tsx';
import { FieldList, Fields, WaitingOn } from '#src/tools/TaskFields.tsx';
import { waitReason } from '#src/tools/waitReason.ts';
import { TaskPull } from '#src/tools/TaskPull.tsx';
import { toBottom } from '#src/tools/TaskTurn.ts';
import { useKeepEnd } from '#src/tools/useKeepEnd.ts';
import { useTurnJumps } from '#src/tools/turnJumps.ts';
import { showHistory, type Version } from '#src/tools/TaskDiff.tsx';
import { CommentBox } from '#src/tools/TaskComment.tsx';
import { TaskScreen } from '#src/tools/TaskScreen.tsx';
import { ChangeSize } from '#src/tools/TaskCode.tsx';
import { PlanStrip } from '#src/tools/PlanStrip.tsx';
import { CoversOfParent } from '#src/tools/coversWord.tsx';
import { QuoteTo, TaskQuotable, useTaskQuote } from '#src/tools/taskQuote.tsx';
import { DraftRun } from '#src/tools/RunPlan.tsx';
import { Verdict } from '#src/tools/Verdict.tsx';
import { Result } from '#src/tools/Review.tsx';
import type { Summary } from '#src/tools/ReadySummary.tsx';
import { ReadyCard } from '#src/tools/ReadyCard.tsx';
import { useAttachments } from '#src/chat/attachments.tsx';
import { FileDropArea } from '#src/ui/fileDrop.tsx';
import { Page } from '#src/ui/Page.tsx';
import { TaskLoading } from '#src/tools/TaskLoading.tsx';
import { Clamped } from '#src/ui/Clamped.tsx';
import { SHARP_TOP } from '#src/ui/Disclosure.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { useKept } from '@handline/app-react';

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

/** The files a task names are its agent's, a temp's too. */
function TaskFiles({ id, children }: { id: number; children: ReactNode }) {
  const t = useRead('task.get', { task: id }).data;
  const agents = useRead('agents.list', {}).data?.agents;
  const agent = t && agents ? filesAgent(t, agents) : null;
  // The page its agent kept for the person goes beside the task, as beside the chat.
  // eslint-disable-next-line no-restricted-syntax -- no click: the kept page is laid by itself
  const openTab = useOpenTab();
  useWebTabBeside(agent ?? '', openTab);
  return <FilesOf.Provider value={agent}>{children}</FilesOf.Provider>;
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
  if (q.isError)
    return <LoadFailed what={`T${id}`} retry={q.refetch} error={q.error} busy={q.isFetching} layout="page" className="m-auto" />;
  if (!t) return <TaskLoading id={id} />;
  // In line for a machine resource: the line says which and who has it, in place of the daemon's gate task it waits on.
  const lease = leases.get(t.id) ?? null;
  const blockers = outsideBlockers(t).filter((b) => !(lease && b.owner === 'gate'));
  const open = !CLOSED.includes(t.state);
  // Blockers have their own rows: "blocked by T<n>" over them would name each twice.
  const why = lease ? null : t.blockers.length ? null : (t.waiting?.text ?? t.block_reason ?? t.hold_reason ?? seat?.waits);
  const mine = open && foundersTurn(t, me);
  const later = mine ? putOff : null;
  const s = later?.state ? { ...STATE.queued, icon: Clock, word: later.state } : look(t, me);
  // The founder's turn is its row in Activity; here only what else the task waits on.
  const waits = open
    ? [
        !mine && lease && (
          <span key="lease" className="flex min-h-7 items-center text-muted">
            <LeaseChip wait={lease} task={t.id} />
          </span>
        ),
        !mine && why && (
          <span key="why" className="py-1 break-words text-fg">
            <Linked text={waitReason(why)} />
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
    <Activity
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
  const waited = waitedIds(open && !mine ? waitingLine(t) : null);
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
              <Verbs id={t.id} open={open} state={t.state} later={later} />
            </Page>
            {waited.length > 0 && waits.length === 0 && (
              <Page>
                <WaitingLine first={waited[0]} />
              </Page>
            )}
          </div>
          <div className="relative flex min-h-0 flex-1 flex-col">
            <ScrollFade box={scroller} keep={`task:${id}`} data-task-scroll={id} className={`min-h-0 flex-1 ${SHARP_TOP}`}>
              <Page className="flex flex-col gap-6 pt-2 pb-4 text-base text-fg">
                <header className="flex flex-col gap-3">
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
                    {!request && <Fields t={t} open={open} seat={seat} waits={waits} />}
                    {request && waits.length > 0 && (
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
                {t.subtasks.length > 0 && <PlanStrip t={t} waited={waited} />}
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
  verdict?: { row: ActivityItem; node: ReactNode; summary?: Summary };
  /** No Activity heading: the story's chat is only this. */
  bare?: boolean;
  task: number;
  /** The founder's comment its agent took as their OK, merge. */
  okFrom?: number;
  items: ActivityItem[];
  /** The row of the founder's open turn. */
  open?: ActivityItem;
  turn?: Turn;
  onReply: (comment: number) => void;
}) {
  // The texts an edited comment had: its history rows. Its 'edited' mark opens them in a window.
  const rows = useTaskHistory(task).data?.rows;
  const earlierOf = (comment?: number | null) =>
    (rows ?? []).filter((r) => r.field === 'comment' && r.comment === comment && r.was && r.now).sort((a, b) => a.at.localeCompare(b.at));
  // A comment an agent revised (--revises) shows once, as its newest version; its earlier ones open from 'edited' with in-place edits.
  const byId = new Map(items.flatMap((i) => (i.comment != null ? [[i.comment, i] as const] : [])));
  const revised = new Set(items.flatMap((i) => (i.revises != null ? [i.revises] : [])));
  const own = (c: ActivityItem): Version[] => {
    const e = earlierOf(c.comment);
    if (!e.length) return [{ text: c.note, at: c.at, by: c.who }];
    return [{ text: e[0].was, at: c.at, by: c.who }, ...e.map((r) => ({ text: r.now, at: r.at, by: r.by }))];
  };
  const versionsOf = (i: ActivityItem): Version[] => {
    const all: Version[] = [];
    for (let c: ActivityItem | undefined = i; c; c = c.revises != null ? byId.get(c.revises) : undefined) all.unshift(...own(c));
    return all;
  };
  // What was there when the task opened just shows; a comment or event that comes later, or a comment's new words, flash.
  const [first] = useState(() => new Set(items.map(keyOf)));
  const fresh = (i: ActivityItem) => (first.has(keyOf(i)) ? '' : 'just-changed');
  const isOpen = (i: ActivityItem) => i === open;
  if (!items.length) return null;
  return (
    <Section title={bare ? null : 'Activity'}>
      <div className="flex flex-col">
        {items.map((i) =>
          i.comment != null && revised.has(i.comment) ? null : i.kind === 'run' && i.proposal ? (
            <RunAsk key={keyOf(i)} p={i.proposal} who={i.who} at={i.at} turn={isOpen(i)} />
          ) : i.kind === 'comment' ? (
            <CommentRow
              key={i.comment != null ? `c${i.comment}` : keyOf(i)}
              i={versionsOf(i).length > 1 ? { ...i, edited: true } : i}
              fresh={fresh(i)}
              turn={isOpen(i)}
              quoted={i.replyTo != null ? (items.find((r) => r.comment === i.replyTo)?.note ?? '(deleted)') : undefined}
              onReply={onReply}
              task={task}
              okTaken={okFrom != null && i.comment === okFrom}
              verdict={verdict?.row === i ? verdict.node : undefined}
              summary={verdict?.row === i ? verdict.summary : undefined}
              onEdited={versionsOf(i).length > 1 ? () => showHistory('Versions of this comment', versionsOf(i)) : undefined}
            />
          ) : (
            <EventRow
              key={keyOf(i)}
              i={i}
              fresh={fresh(i)}
              turn={isOpen(i) ? turn : undefined}
              verdict={verdict?.row === i ? verdict.node : undefined}
              summary={verdict?.row === i ? verdict.summary : undefined}
            />
          ),
        )}
      </div>
    </Section>
  );
}

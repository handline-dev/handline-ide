import { UnreadDot } from '#src/ui/Dot.tsx';
import { agentsWait, useLoginNeed, useNameOf, useProposalWords, useRead, useWrite, type LoginNeed } from '@handline/app-data';
import type { PendingRequest, RequestsViewRow } from '@handline/client';
import { askerName, pickGroup, turnRow, type Picked } from '@handline/app-core/requests';
import type { HardDrive } from 'lucide-react';
import {
  AtSign,
  KeyRound,
  ListChecks,
  Lightbulb,
  MailWarning,
  MessageCircleQuestion,
  ShieldQuestion,
  Signpost,
  SquareArrowOutUpRight,
  UserRound,
} from 'lucide-react';
import { motion } from 'framer-motion';
import { useEffect, type MouseEvent, type ReactNode } from 'react';
import { RowMenu, usePick, useRowBusy } from '#src/requests/RowMenu.tsx';
import { TurnQuick } from '#src/requests/TurnQuick.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toast } from '#src/ui/toast.tsx';
import { agoOrDate, isPersonKey, promptHead, runOutcome } from '@handline/app-core/shared';
import { focusIn } from '#src/layout/focus.ts';
import { chatOf, proposalOf, taskOf } from '#src/layout/kinds.tsx';
import { useNewTab, useOpenable } from '#src/layout/openable.tsx';
import type { Gesture } from '#src/layout/openTab.tsx';
import { openSettings } from '#src/settings/open.ts';
import { useLost } from '#src/connection/lost.ts';
import { useCluster } from '#src/connection/clusters.tsx';
import { goToTurnOf } from '#src/tools/TaskTurn.ts';
import { alertWords, WARN, WARN_WORD } from '#src/requests/warnings.ts';
import { useAccountLabel } from '#src/usage/AccountName.tsx';
import { usePreview, useRefs } from '#src/ui/refs.tsx';
import { spring } from '#src/motion.ts';
import { Holds } from '#src/requests/Holds.tsx';
import { OpenPage } from '#src/tools/OpenPage.tsx';
import { LoginActions } from '#src/usage/LoginNeed.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { PromptLine } from '#src/requests/PromptLine.tsx';
import { KindIcon, kindOf } from '#src/requests/KindIcon.tsx';
import { AskLine, RunLine } from '#src/requests/RunLine.tsx';

// @sort-keys
const KIND: Record<PendingRequest['kind'], typeof HardDrive> = {
  allow: ShieldQuestion,
  ask: MessageCircleQuestion,
  decide: Signpost,
  warning: MailWarning,
};

/** What kind of thing waits on the founder, at a glance; the word in the grey line says it too. */
function turnIcon(p: PendingRequest): ReactNode {
  if (p.warning) {
    const W = WARN[p.warning.kind];
    return <W size={16} className="text-warning-text" />;
  }
  const K = p.source === 'proposal' ? Lightbulb : KIND[p.kind];
  return <K size={16} className="text-muted" />;
}

/** In Requests, what a row is about: a task, an account, or the warning's own thing. */
function subjectIcon(p: PendingRequest, kind?: string): ReactNode {
  // Asked by another person, by naming you.
  if (p.task !== null && p.kind !== 'warning' && isPersonKey(p.agent)) return <AtSign size={16} className="text-muted" />;
  if (p.task !== null) return <ListChecks size={16} className="text-muted" />;
  if (p.source === 'proposal') return <KindIcon kind={kind} />;
  if (p.warning?.kind === 'login') return <UserRound size={16} className="text-warning-text" />;
  return turnIcon(p);
}

// @sort-keys
const ASK: Record<PendingRequest['kind'], string> = {
  allow: 'Allow?',
  ask: 'Question',
  decide: 'Decide',
  warning: 'Warning',
};

// The box sits at the row's left: over the icon on hover, and while rows are picked in a gap that opens beside it.
const BOX = 'absolute top-2 left-2 z-10';
const BOX_HIDDEN = 'opacity-0 group-hover/line:opacity-100 focus-visible:opacity-100';

/** One row. In Requests (not the Alerts popover) it can be picked: Shift+click, or its check box, over the icon on hover and left of it while
 * any row is picked, when a click picks more. A right-click opens its menu. A row dims while a write on it is on its way. */
function Line({
  title,
  meta,
  opens,
  onOpen,
  focus,
  here,
  mark,
  icon,
  row,
  trailing,
  hint,
  lead,
  who,
  asks,
  wait,
  answers,
  below,
  onPick,
  chosen,
  word,
  peek,
}: {
  /** In a popover for noticing: no new-tab button. */
  peek?: boolean;
  /** Under the row's text, outside its button: links of its own. */
  below?: ReactNode;
  /** Another cluster's name, at the row's end. */
  word?: ReactNode;
  /** A plain click calls this instead of opening; `chosen` marks the shown row. */
  onPick?: () => void;
  chosen?: boolean;
  title: string;
  /** Where a click lands, shown while the pointer rests on the row. */
  hint?: string;
  meta: ReactNode;
  /** The tab the row opens; null for a row that opens no tab, only `here`. */
  opens: string | null;
  onOpen?: (how: Gesture) => void;
  focus?: () => void;
  here?: () => void;
  /** Shown at the row's end while the pointer is on it: a dismiss, or a proposal's answer. */
  trailing?: ReactNode;
  mark?: boolean;
  icon: ReactNode;
  row: Picked;
  /** In Requests' own list: the task number (or HR) in its own column, who asked after the title, the wait at the end, and answers
   * always shown under it. */
  lead?: string;
  who?: string;
  /** Beside who asks, in Your turn's colour: "2 asks" when the row holds two. */
  asks?: string;
  wait?: string;
  answers?: ReactNode;
}) {
  const pick = usePick();
  const picked = !!pick?.picked.has(row.key);
  let hinted = '';
  if (pick?.hint?.has(row.key)) hinted = 'ring-2 ring-accent ring-inset';
  else if (pick?.hint && picked) hinted = 'opacity-50';
  const rowBusy = useRowBusy();
  const busy = !!pick && rowBusy(row);
  const picking = !!pick?.picked.size;
  // While one kind is picked, the other kind dims: it cannot join this pick.
  const first = pick?.picked.values().next().value;
  const apart = !!first && pickGroup(first) !== pickGroup(row);
  // In Requests the row has its own menu (RowMenu), with the open items at its top.
  const open = useOpenable(opens, { onOpen, focus, here, menu: !pick });
  const listed = pick?.listed;
  useEffect(() => {
    if (!listed) return;
    listed.set(row.key, row);
    return () => void listed.delete(row.key);
  }, [listed, row]);
  const newTab = useNewTab(opens, { onOpen, focus, here });
  const look = busy ? 'pointer-events-none opacity-50' : apart ? 'opacity-40' : '';
  const togglePick = (e: MouseEvent<HTMLInputElement>) => {
    if (!pick) return;
    if (apart) return toast(APART, { tone: 'warning' });
    if (e.shiftKey) return pick.range(row);
    return pick.toggle(row);
  };
  const openRow = (e: MouseEvent<HTMLButtonElement>) => {
    if (pick && apart) return void toast(APART, { tone: 'warning' });
    if (onPick && !e.metaKey && !e.ctrlKey && !e.altKey) return onPick();
    open.onClick(e);
  };
  // The hover buttons sit over the row's right end: what is there (the time, the chip) steps aside while they show.
  const covered = !!((trailing && !peek) || (opens && !picking && !peek));
  const aside = covered ? 'group-hover/line:invisible group-focus-within/line:invisible' : '';
  const line = (
    // The check box sits beside the row's button, not inside it: a box in a button is no box to the keyboard.
    <div
      data-pick-key={pick ? row.key : undefined}
      className={`group/line relative flex ${lead !== undefined ? 'border-b border-border' : 'rounded-md'} ${chosen ? 'bg-selected' : 'hover:bg-hover/30'} ${hinted} ${look}`}
    >
      {pick && (
        <input
          type="checkbox"
          aria-label={`Pick ${title}`}
          checked={picked}
          onChange={() => undefined}
          // A Shift-click picks every row from the last one toggled to this one.
          onClick={togglePick}
          className={`size-4 shrink-0 accent-accent ${BOX} ${picking ? '' : BOX_HIDDEN}`}
        />
      )}
      {pick && <motion.span aria-hidden initial={false} animate={{ width: picking ? 24 : 0 }} transition={spring} className="shrink-0" />}
      <div className="flex min-w-0 flex-1 flex-col">
        <button
          type="button"
          {...open}
          // A click opens the row, picked or not: only its box picks.
          onClick={openRow}
          onAuxClick={open.onAuxClick}
          onKeyDown={open.onKeyDown}
          title={hint}
          className={`flex min-w-0 flex-1 gap-2.5 text-left ${lead === undefined ? 'px-2 py-1.5' : answers ? 'px-2 pt-3 pb-2' : 'px-2 py-3'}`}
        >
          {lead !== undefined ? (
            // A Requests row: the task number in the title's line, the text under both from the row's left edge.
            <span className="flex min-w-0 flex-1 flex-col gap-0.5">
              <span className="flex min-w-0 items-baseline gap-2">
                <span
                  className={`grid h-lh w-4 shrink-0 self-start place-items-center ${pick && !picking ? 'group-hover/line:invisible' : ''}`}
                >
                  {icon}
                </span>
                {lead && <span className="shrink-0 text-muted tabular-nums">{lead}</span>}
                <span className="truncate font-medium text-fg">{title}</span>
                {who && !answers && <span className="shrink-0 text-muted">{who}</span>}
                {asks && <span className="shrink-0 text-waiting">· {asks}</span>}
                {wait && (
                  <span className={`ml-auto flex shrink-0 items-center gap-1.5 self-center pl-3 text-xs text-muted tabular-nums ${aside}`}>
                    {mark && <UnreadDot label="New" />}
                    {wait}
                  </span>
                )}
                {word && <span className={`flex shrink-0 items-center ${wait ? '' : 'ml-auto pl-3'} ${aside}`}>{word}</span>}
              </span>
              {/* The answers sit over the row's bottom-right: the text keeps their room. */}
              {answers ? (
                <span className="flex min-h-7 min-w-0 items-center gap-1.5 pr-44 pl-6.5">
                  {who && <span className="shrink-0 text-fg">{who}</span>}
                  {who && meta && <span className="shrink-0 text-muted">·</span>}
                  {meta && <span className="truncate text-muted">{meta}</span>}
                </span>
              ) : (
                meta && <span className="line-clamp-2 break-words text-muted">{meta}</span>
              )}
            </span>
          ) : (
            <>
              <span
                className={`relative mt-0.5 grid size-4 shrink-0 place-items-center ${pick && !picking ? 'group-hover/line:invisible' : ''}`}
              >
                {icon}
                {mark && <UnreadDot className="absolute -top-0.5 -right-0.5" />}
              </span>
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="flex min-w-0 items-baseline gap-2">
                  <span className={`text-fg ${peek ? 'line-clamp-3 break-words' : 'truncate'}`}>{title}</span>
                  {who && <span className="shrink-0 text-muted">{who}</span>}
                  {wait && <span className="ml-auto shrink-0 pl-3 text-xs text-muted tabular-nums">{wait}</span>}
                </span>
                <span className="line-clamp-2 break-words text-xs text-muted">{meta}</span>
              </span>
            </>
          )}
        </button>
        {below}
      </div>
      {answers && <span className="absolute right-2 bottom-2 flex items-center gap-2">{answers}</span>}
      {/* In a popover there is no hover to find them by: the answers stay in view, beside the text. */}
      {peek && trailing && <span className="flex shrink-0 items-center pr-1.5">{trailing}</span>}
      {covered && (
        <span className="absolute top-1.5 right-1.5 hidden items-center gap-1 rounded-md bg-surface group-hover/line:flex group-focus-within/line:flex">
          {trailing}
          {opens && !picking && !peek && (
            <IconButton className="size-6!" label="Open in new tab" onClick={newTab}>
              <SquareArrowOutUpRight size={14} />
            </IconButton>
          )}
        </span>
      )}
    </div>
  );
  return pick ? (
    <RowMenu row={row} open={{ opens, onOpen, focus, here }}>
      {line}
    </RowMenu>
  ) : (
    line
  );
}

/** Where a row opens: its task; for a daemon warning, the account, the chat or the settings it is about; else the asking agent's
 * chat, or Requests. Null for the disk warning, which opens Settings. */
/** A full row's lead: its warning's word; a task's number is in its detail, and a proposal has none. */
export function leadOf(p: PendingRequest): string {
  return p.warning ? WARN_WORD[p.warning.kind] : '';
}

export function turnOpens(p: PendingRequest, asker?: string | null): string | null {
  const w = p.warning;
  if (p.task !== null) return taskOf(p.task);
  // A proposal is answered in the chat of the agent that asked, where its card waits; one the daemon made opens on its own.
  if (p.source === 'proposal' && p.id) return asker ? chatOf(asker) : proposalOf(Number(p.id));
  if (w?.account && w.kind === 'login') return 'usage';
  if (w?.kind === 'disk') return null;
  if (w?.agent) return chatOf(w.agent);
  // A permission or a question without a task is asked in the agent's chat.
  return p.agent ? chatOf(p.agent) : 'requests';
}

/** In Requests' own list, a proposal's answers always show; the others' on hover. A turn's Open page shows in their place. */
const answersShown = (p: PendingRequest) => p.source === 'proposal';

type TurnLineProps = {
  /** The bar's Your turn popover: it notices, so no new-tab button. */
  peek?: boolean;
  word?: ReactNode;
  p: PendingRequest;
  onOpened?: () => void;
  until?: string;
  full?: boolean;
  onPick?: () => void;
  chosen?: boolean;
};

/** Something waiting on the founder: what is asked, who asks (an agent, or the daemon itself), how long ago. */
export function TurnLine(props: TurnLineProps) {
  const need = 'login_need' in props.p ? (props.p as RequestsViewRow).login_need : undefined;
  return need ? <LoginLine {...props} need={need} /> : <AskedLine {...props} />;
}

/** A login agents wait for on a device: how many wait, and the account and Log in under it. It opens the device's page. */
function LoginLine({ p, need, full, peek, word, onOpened }: TurnLineProps & { need: LoginNeed }) {
  const { title, running, failed } = useLoginNeed(need);
  const cluster = useCluster();
  const agents = (p as RequestsViewRow).agents?.length ?? 0;
  return (
    <Line
      mark={!full || (p as RequestsViewRow).new === true}
      peek={peek}
      row={turnRow(p)}
      word={word}
      title={title}
      icon={running ? <Spinner /> : <KeyRound size={16} className="text-muted" />}
      meta={agentsWait(agents)}
      {...(full && {
        lead: '',
        wait: agoOrDate(p.last_at),
        below: (
          <span className="flex flex-col items-start gap-2 px-2 pb-3">
            {failed && <span className="break-words text-danger">{failed}</span>}
            <LoginActions need={need} />
          </span>
        ),
      })}
      opens={null}
      here={() => openSettings({ section: 'devices', device: need.machine, cluster })}
      onOpen={onOpened}
    />
  );
}

function AskedLine({ p, onOpened, until, full, onPick, chosen, word, peek }: TurnLineProps) {
  const nameOf = useNameOf();
  const accountLabel = useAccountLabel();
  const refs = useRefs();
  const preview = usePreview();
  const cluster = useCluster();
  const lost = useLost();
  const daemon = p.kind === 'warning' || p.agent === null;
  // A proposal is called by what it does, under it its reason; the daemon's title is `<kind> <agent>`.
  // A Requests row carries its proposal; a row from elsewhere (a workspace page) reads it.
  const carried = 'proposal' in p ? (p as RequestsViewRow).proposal : undefined;
  const listed = useRead('proposal.list', {}, { enabled: carried === undefined && p.source === 'proposal' }).data?.proposals;
  const words = useProposalWords();
  const proposal = carried ?? listed?.find((x) => p.source === 'proposal' && String(x.id) === p.id);
  const opens = turnOpens(p, proposal?.requested_by !== 'human' ? proposal?.requested_by : null);
  const login = p.warning?.kind === 'login' ? p.warning.account : undefined;
  // A notice asks nothing: opening it is reading it, so it goes, as a note does once read.
  const dismiss = useWrite('warning.dismiss');
  const notice = p.warning?.kind === 'notice' && p.id ? p.id : null;
  // A run on a task is that task's ask: the row is the task's, the run a line under its title, beside another ask it holds.
  const taskRun = p.task !== null && proposal?.kind === 'run' ? proposal : undefined;
  const asks = taskRun && p.ask && !runOutcome(taskRun) ? 2 : 1;
  const agentName = p.agent ? nameOf(p.agent) : undefined;
  const who = taskRun ? agentName : askerName(p, { proposal, nameOf });
  const prompt = 'prompt' in p ? (p as RequestsViewRow).prompt : undefined;
  const head = prompt ? promptHead(prompt) : undefined;
  const fullMeta = (): ReactNode => {
    if (taskRun) return '';
    if (head) return <PromptLine head={head} />;
    if (proposal?.reason) return preview(proposal.reason);
    if (proposal?.run?.state === 'running') return '';
    if (p.ask) return preview(p.ask);
    // the icon and its word already say what it is
    return p.warning ? '' : ASK[p.kind];
  };
  const openLine = () => {
    if (notice && !lost) dismiss.mutate({ id: notice });
    // The task opens at what it asks of the founder, as the Your turn click does.
    if (p.task !== null && p.kind !== 'warning') goToTurnOf(p.task);
    onOpened?.();
  };
  return (
    <Line
      mark={!full || (p as RequestsViewRow).new === true}
      peek={peek}
      row={turnRow(p)}
      word={word}
      onPick={onPick}
      chosen={chosen}
      title={
        proposal && !taskRun
          ? words.title(proposal)
          : head
            ? refs(head.title)
            : (peek && p.warning && alertWords(p.warning, nameOf, accountLabel)) || refs(p.title)
      }
      icon={full ? subjectIcon(p, kindOf(proposal) ?? undefined) : turnIcon(p)}
      {...(full && {
        lead: leadOf(p),
        who,
        asks: asks > 1 ? `${asks} asks` : undefined,
        wait: until ?? agoOrDate(p.last_at),
        answers: taskRun ? undefined : answersShown(p) ? <TurnQuick p={p} /> : p.page ? <OpenPage agent={p.page.agent} /> : undefined,
        below: (
          <>
            {taskRun && p.task !== null && (
              <span className="flex flex-col gap-1.5 px-2 pb-3">
                {taskRun && p.ask && <AskLine text={preview(p.ask ?? '')} />}
                <RunLine p={taskRun} task={p.task} />
              </span>
            )}
            <Holds p={p} />
          </>
        ),
      })}
      meta={
        full
          ? fullMeta()
          : peek && p.warning
            ? agoOrDate(p.last_at)
            : [
                until ?? ASK[p.kind],
                daemon ? 'Handline' : nameOf(p.agent!),
                p.task !== null && `T${p.task}`,
                p.ask && preview(p.ask),
                agoOrDate(p.last_at),
              ]
                .filter(Boolean)
                .join(' · ')
      }
      opens={opens}
      here={opens ? undefined : () => openSettings({ cluster })}
      trailing={full && answersShown(p) ? undefined : <TurnQuick p={p} />}
      hint={p.task !== null && (p.kind === 'ask' || p.kind === 'decide') ? `Opens the question in T${p.task}` : undefined}
      focus={login ? () => focusIn('usage', '', login) : undefined}
      onOpen={openLine}
    />
  );
}

/** Said when a dimmed row is clicked while the other kind is picked. */
const APART = 'One kind at a time';

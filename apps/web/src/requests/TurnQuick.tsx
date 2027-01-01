// A Requests row's answers: a proposal's Allow or Deny, a warning's dismiss, or Later.
import { useCardOnlyIds, useNameOf, usePending, useProposalAnswer, useRead, useWrite } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { HangPlace, PendingRequest, Proposal, RequestsViewRow } from '@handline/client';
import { laterKey, laterPress, turnKey } from '@handline/app-core/requests';
import { useState } from 'react';
import { ArrowRight, Check, ChevronDown, Clock, Play, X } from 'lucide-react';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { NotePopover } from '#src/requests/NotePopover.tsx';
import { openMoveWindow } from '#src/workspace/MoveTo.tsx';
import { useLost } from '#src/connection/lost.ts';
import { useRowActions } from '#src/requests/RowMenu.tsx';
import { useWarningAction, type WarningAction } from '#src/requests/warningAction.tsx';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toast } from '#src/ui/toast.tsx';
import { RunMark } from '#src/chat/RunMark.tsx';
import { StopRun } from '#src/chat/CommandBlock.tsx';
import { PullAnswers } from '#src/requests/PullAnswers.tsx';
import { forgetAllowed, markAllowed } from '#src/chat/runAllowed.ts';

/** A proposal's Allow (Run for a command) or Deny; a daemon warning's dismiss, kept by the daemon while its cause
 *  lasts; else the clock, which puts the row off three days (Later). An Allow names the subject proposal.list showed; one the daemon refuses as
 *  changed since stays off on this row, so a changed proposal is opened and read before it is allowed. */
export function TurnQuick({ p }: { p: PendingRequest }) {
  const act = useRowActions();
  const actionOf = useWarningAction();
  const puttingOff = usePending('prefs.set');
  const now = useNow();
  const { until, date } = laterPress(now);
  const lost = useLost();
  const cardOnly = useCardOnlyIds();
  const nameOf = useNameOf();
  const pull = 'pull' in p ? (p as RequestsViewRow).pull : undefined;
  if (pull && p.task !== null && p.agent) return <PullAnswers task={p.task} agent={nameOf(p.agent)} pull={pull} />;
  if (p.source === 'proposal' && p.id) return cardOnly.has(Number(p.id)) ? null : <ProposalAnswers id={Number(p.id)} />;
  if (p.source === 'machine' && p.id) {
    const id = p.id;
    const warned = actionOf(p.warning ?? { kind: '' });
    return (
      <>
        {warned && <WarningButton action={warned} />}
        <DismissWarning id={id} />
      </>
    );
  }
  const later = laterKey(p);
  if (!later) return null;
  return (
    <IconButton
      label={`Later · until ${date}`}
      disabled={lost}
      busy={puttingOff.some((w) => later in (w.changes.nav?.later ?? {}))}
      onClick={() => void act.later([{ keys: [turnKey(p)], later }], until)}
    >
      <Clock size={14} />
    </IconButton>
  );
}

export function WarningButton({ action }: { action: WarningAction }) {
  return (
    <Button icon={action.icon} busy={action.busy} onClick={action.run}>
      {action.label}
    </Button>
  );
}

export function DismissWarning({ id }: { id: string }) {
  const dismiss = useWrite('warning.dismiss');
  const lost = useLost();
  const dismissTurn = () => dismiss.mutate({ id });
  return (
    <IconButton label="Dismiss" disabled={lost} onClick={dismissTurn}>
      <X size={14} />
    </IconButton>
  );
}

/** A proposal's Deny and Allow (`runFirst`: Allow first). `worktrees`: the answer for each retire step whose worktree holds work.
 *  `refusalOnRow`: steps beside the buttons say a refused apply themselves. `withNote`: on the detail, Deny opens a panel for words to
 *  `agent`, and Allow has a chevron with the same panel. */
export function ProposalAnswers({
  id,
  runFirst,
  kind,
  worktrees,
  refusalOnRow,
  place,
  withNote,
}: {
  id: number;
  runFirst?: boolean;
  kind?: Proposal['kind'];
  worktrees?: Record<string, 'save' | 'force'>;
  refusalOnRow?: boolean;
  place?: HangPlace;
  withNote?: { agent: string; words: string; write: (v: string) => void };
}) {
  const [mode, setMode] = useState<'reject' | 'approve' | null>(null); // not kept: the note popover open under the button, closed when the person leaves
  const [refusal, setRefusal] = useState<string | null>(null);
  const {
    listed,
    asked,
    changed,
    noPlace,
    unread,
    reviewUnread,
    kindUnknown,
    answer: press,
  } = useProposalAnswer(id, kind, { inline: !!withNote });
  const workspaces = useRead('workspaces.list', {}).data?.workspaces;
  // A move he allowed goes on in its window, at its progress.
  const openMoved = (name: string) => {
    const key = workspaces?.find((w) => w.name === name)?.key;
    if (key) openMoveWindow(key);
  };
  const off = useLost() || !!asked || reviewUnread || kindUnknown;
  const cannotAllow = changed || noPlace || unread;
  const answer = async (decision: 'approve' | 'reject', words?: string) => {
    if (decision === 'approve' && listed?.kind === 'run') markAllowed(id);
    setRefusal(null);
    const r = await press(decision, { worktrees, place, note: words, grant: listed?.sandbox ? 'once' : undefined });
    if (r.end === 'taken') {
      if (decision === 'approve' && listed?.move) openMoved(listed.move.workspace);
      setMode(null);
      return withNote?.write('');
    }
    forgetAllowed(id);
    if (r.end === 'changed') toast('Proposal changed · open it first', { tone: 'warning' });
    else if (r.end === 'refused' && r.said && !r.told && !(refusalOnRow && r.onStep)) {
      if (withNote && mode) setRefusal(r.said);
      else toast(`Did not answer: ${r.said}`, { tone: 'warning' });
    }
  };
  // A secret ask is answered on its card, where its values are typed.
  if (listed?.kind === 'secret') return null;
  // A run he started stays on his turn while it runs: how far it is, and its Stop.
  if (listed?.run?.state === 'running')
    return (
      <span className="flex items-center gap-2 text-muted">
        <RunMark mark="running" />
        Running
        {listed.run.terminal && <StopRun terminal={listed.run.terminal} proposal={id} />}
      </span>
    );
  const moving = !!listed?.move;
  const denyWord = moving ? "Don't move" : 'Deny';
  const denyButton = (
    <Button icon={<X />} disabled={off} busy={asked === 'reject' && !mode} onClick={withNote ? undefined : () => void answer('reject')}>
      {denyWord}
    </Button>
  );
  const toggle = (o: boolean) => {
    setRefusal(null);
    setMode(o ? (mode ?? 'reject') : null);
  };
  const sending = mode === 'approve' ? 'approve' : 'reject';
  const deny = withNote ? (
    <Popover side="bottom" align="end" open={mode !== null} onOpenChange={toggle} trigger={denyButton}>
      <NotePopover
        title={mode === 'approve' ? `Allow with a note to ${withNote.agent}` : `${denyWord} · note to ${withNote.agent}`}
        icon={mode === 'approve' ? <Check /> : <X />}
        go={mode === 'approve' ? 'Allow' : denyWord}
        words={withNote.words}
        write={withNote.write}
        busy={asked === sending}
        refusal={refusal}
        disabled={off || (mode === 'approve' && (!listed || cannotAllow))}
        onClose={() => setMode(null)}
        onGo={() => void answer(sending, withNote.words.trim() || undefined)}
      />
    </Popover>
  ) : (
    denyButton
  );
  const verb = moving ? 'Move' : listed?.kind === 'run' ? 'Run' : listed?.sandbox ? 'Allow once' : 'Allow';
  const run = (
    <span className="flex items-center">
      <Button
        disabled={off || !listed || cannotAllow}
        busy={asked === 'approve' && !mode}
        className={withNote ? 'rounded-r-none' : undefined}
        title={
          changed ? 'Changed · open it first' : noPlace ? 'No place to hang it' : listed && !unread ? undefined : 'Reading the proposal'
        }
        onClick={() => void answer('approve')}
        variant="primary"
        icon={moving ? <ArrowRight /> : listed?.kind === 'run' ? <Play /> : <Check />}
      >
        {verb}
      </Button>
      {withNote && (
        <Menu
          align="end"
          trigger={
            <Button
              variant="primary"
              icon={<ChevronDown />}
              disabled={off || !listed || cannotAllow}
              aria-label={`${verb} with a note`}
              title={`${verb} with a note`}
              className="-ml-px rounded-l-none"
            />
          }
        >
          <MenuItem onClick={() => setMode('approve')}>{verb} with a note</MenuItem>
        </Menu>
      )}
    </span>
  );
  return runFirst ? (
    <>
      {run}
      {deny}
    </>
  ) : (
    <>
      {deny}
      {run}
    </>
  );
}

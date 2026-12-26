// A Requests row's answers: a proposal's Allow or Deny, a warning's dismiss, or Later.
import { useCardOnlyIds, usePending, useProposalAnswer, useRead, useWrite } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { HangPlace, PendingRequest, Proposal } from '@handline/client';
import { laterKey, laterPress, turnKey } from '@handline/app-core/requests';
import { ArrowRight, Check, Clock, Play, Settings, X } from 'lucide-react';
import { openMoveWindow } from '#src/workspace/MoveTo.tsx';
import { openSettings } from '#src/settings/open.ts';
import { useLost } from '#src/connection/lost.ts';
import { useRowActions } from '#src/requests/RowMenu.tsx';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toast } from '#src/ui/toast.tsx';
import { RunMark } from '#src/chat/RunMark.tsx';
import { StopRun } from '#src/chat/CommandBlock.tsx';
import { forgetAllowed, markAllowed } from '#src/chat/runAllowed.ts';

/** A proposal's Allow (Run for a command) or Deny; a daemon warning's dismiss, kept by the daemon while its cause
 *  lasts; else the clock, which puts the row off three days (Later). An Allow names the subject proposal.list showed; one the daemon refuses as
 *  changed since stays off on this row, so a changed proposal is opened and read before it is allowed. */
export function TurnQuick({ p }: { p: PendingRequest }) {
  const act = useRowActions();
  const dismiss = useWrite('warning.dismiss');
  const puttingOff = usePending('prefs.set');
  const now = useNow();
  const { until, date } = laterPress(now);
  const lost = useLost();
  const cardOnly = useCardOnlyIds();
  if (p.source === 'proposal' && p.id) return cardOnly.has(Number(p.id)) ? null : <ProposalAnswers id={Number(p.id)} />;
  if (p.source === 'machine' && p.id) {
    const id = p.id;
    const w = p.warning;
    // A login's answer is Settings > Accounts; the other warnings are dismissed.
    if (w?.kind === 'login')
      return (
        <IconButton label="Open Settings" onClick={() => openSettings({ section: 'accounts', account: w.account ?? undefined })}>
          <Settings size={14} />
        </IconButton>
      );
    const dismissTurn = () => dismiss.mutate({ id });
    return (
      <>
        <IconButton label="Dismiss" disabled={lost} onClick={dismissTurn}>
          <X size={14} />
        </IconButton>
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

/** A proposal's Deny and Allow; `runFirst` puts Allow before Deny, as under a command. `worktrees`: the founder's answer for each retire
 *  step whose worktree holds work. `refusalOnRow`: the steps are drawn beside the buttons, so a refused apply is said on its step row and
 *  not again in a toast. `place`: where the steps say a thing will hang. `note`: the words written on the page, which either answer takes. */
export function ProposalAnswers({
  id,
  runFirst,
  kind,
  worktrees,
  refusalOnRow,
  place,
  note,
  onRefused,
}: {
  id: number;
  runFirst?: boolean;
  kind?: Proposal['kind'];
  worktrees?: Record<string, 'save' | 'force'>;
  refusalOnRow?: boolean;
  place?: HangPlace;
  note?: { words: string; taken: () => void };
  /** The pane draws a refusal itself, as a card above its buttons: it is told the line (null when a new press starts), and no toast says it. */
  onRefused?: (line: string | null) => void;
}) {
  const {
    listed,
    asked,
    changed,
    noPlace,
    unread,
    reviewUnread,
    kindUnknown,
    answer: press,
  } = useProposalAnswer(id, kind, { inline: !!onRefused });
  const workspaces = useRead('workspaces.list', {}).data?.workspaces;
  // A move he allowed goes on in its window, at its progress.
  const openMoved = (name: string) => {
    const key = workspaces?.find((w) => w.name === name)?.key;
    if (key) openMoveWindow(key);
  };
  const off = useLost() || !!asked || reviewUnread || kindUnknown;
  const cannotAllow = changed || noPlace || unread;
  const answer = async (decision: 'approve' | 'reject') => {
    if (decision === 'approve' && listed?.kind === 'run') markAllowed(id);
    onRefused?.(null);
    const r = await press(decision, { worktrees, place, note: note?.words, grant: listed?.sandbox ? 'once' : undefined });
    if (r.end === 'taken') {
      if (decision === 'approve' && listed?.move) openMoved(listed.move.workspace);
      return note?.taken();
    }
    forgetAllowed(id);
    if (r.end === 'changed') toast('Proposal changed · open it first', { tone: 'warning' });
    else if (r.end === 'refused' && r.said && !(refusalOnRow && r.onStep)) {
      if (onRefused) onRefused(r.said);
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
  const deny = (
    <Button icon={<X />} disabled={off} busy={asked === 'reject'} onClick={() => void answer('reject')}>
      {moving ? "Don't move" : note?.words ? 'Deny with note' : 'Deny'}
    </Button>
  );
  const verb = moving ? 'Move' : listed?.kind === 'run' ? 'Run' : listed?.sandbox ? 'Allow once' : 'Allow';
  const run = (
    <Button
      disabled={off || !listed || cannotAllow}
      busy={asked === 'approve'}
      title={changed ? 'Changed · open it first' : noPlace ? 'No place to hang it' : listed && !unread ? undefined : 'Reading the proposal'}
      onClick={() => void answer('approve')}
      variant="primary"
      icon={moving ? <ArrowRight /> : listed?.kind === 'run' ? <Play /> : <Check />}
    >
      {note?.words ? `${verb} with note` : verb}
    </Button>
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

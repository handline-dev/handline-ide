// A Requests row's answers: a proposal's Allow or Deny, a warning's dismiss, or Later.
import { classify, isSettled, sentence, useProposals, useWrite } from '@handline/app-data';
import type { PendingRequest } from '@handline/client';
import { laterKey, tomorrowAt9, turnKey } from '@handline/app-core/requests';
import { Check, Play, Settings, X } from 'lucide-react';
import { openSettings } from '#src/settings/open.ts';
import { useState } from 'react';
import { useRowActions } from '#src/requests/RowMenu.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toast } from '#src/ui/toast.tsx';
import { useCluster } from '#src/connection/clusters.tsx';
import { goneKey, useGoneAlerts } from '#src/requests/gone.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { RunMark } from '#src/chat/RunMark.tsx';
import { StopRun } from '#src/chat/CommandBlock.tsx';

/** A proposal's Allow (Run for a command) or Deny; a daemon warning's dismiss, kept by the daemon while its cause
 *  lasts; else a dismiss until tomorrow 09:00 (Later). An Allow names the subject proposal.list showed; one the daemon refuses as
 *  changed since stays off on this row, so a changed proposal is opened and read before it is allowed. */
export function TurnQuick({ p }: { p: PendingRequest }) {
  const act = useRowActions();
  const dismiss = useWrite('warning.dismiss');
  const putOff = useAction();
  const cluster = useCluster();
  const { hide, show } = useGoneAlerts();
  if (p.source === 'proposal' && p.id) return <ProposalAnswers id={Number(p.id)} />;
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
    const dismissTurn = () => {
      const key = goneKey(cluster, id);
      hide([key]);
      // The row unmounts at once, so the refusal is read from the promise, not a mutate callback.
      void dismiss.mutateAsync({ id }).catch((e: unknown) => {
        show([key]);
        toastFailed('Did not dismiss', e);
      });
    };
    return (
      <>
        <IconButton label="Dismiss" disabled={dismiss.isPending} onClick={dismissTurn}>
          <X size={14} />
        </IconButton>
      </>
    );
  }
  const later = laterKey(p);
  // A note is not put off: opening its task reads it.
  if (!later || p.kind === 'note') return null;
  return (
    <IconButton
      label="Dismiss until tomorrow 09:00"
      busy={putOff.busy}
      onClick={() => void putOff.go(() => act.later([{ keys: [turnKey(p)], later }], tomorrowAt9(Date.now())))}
    >
      <X size={14} />
    </IconButton>
  );
}

/** A proposal's Deny and Allow (with a play mark for a command); `runFirst` puts Allow before Deny, as under a command.
 *  `worktrees`: the founder's answer for each retire step whose worktree holds work. `refusalOnRow`: the steps are drawn beside the
 *  buttons, so a refused apply is said on its step row (from the proposal's error) and not again in a toast. */
export function ProposalAnswers({
  id,
  runFirst,
  worktrees,
  refusalOnRow,
}: {
  id: number;
  runFirst?: boolean;
  worktrees?: Record<string, 'save' | 'force'>;
  refusalOnRow?: boolean;
}) {
  const decide = useWrite('proposal.decide');
  const listed = useProposals().data?.proposals.find((x) => x.id === id);
  const [changed, setChanged] = useState(false);
  const [asked, setAsked] = useState<'approve' | 'reject' | null>(null);
  // Busy until the list shows the answer, so the card turns on the daemon's result, never before it.
  const busy = decide.isPending || (decide.isSuccess && listed?.state === 'open');
  const answer = (decision: 'approve' | 'reject') => {
    setAsked(decision);
    // A promise, not mutate's callbacks: the refusal is said even once the row is gone.
    decide
      .mutateAsync({
        proposal: id,
        decision,
        ...(decision === 'approve' && listed ? { subject: listed.subject } : {}),
        ...(decision === 'approve' && worktrees && Object.keys(worktrees).length ? { worktrees } : {}),
      })
      .catch((e: unknown) => {
        if (isSettled(e)) return; // the card shows how it ended
        const f = classify(e);
        if (f.kind === 'refused' && f.gate === 'proposal_changed') {
          setChanged(true);
          toast('Proposal changed · open it first', { tone: 'warning' });
        } else if (refusalOnRow && f.kind === 'refused' && !f.gate) {
          // An apply that failed: the proposal is open again with the sentence as its error, drawn on the step it names.
        } else if (sentence(f)) toast(`Did not answer: ${sentence(f)}`, { tone: 'warning' });
      });
  };
  // A run he started stays on his turn while it runs: how far it is, and its Stop.
  if (listed?.run?.state === 'running')
    return (
      <span className="flex items-center gap-2 text-muted">
        <RunMark mark="running" />
        Running
        {listed.run.terminal && <StopRun terminal={listed.run.terminal} proposal={id} />}
      </span>
    );
  const deny = (
    <Button disabled={busy} busy={busy && asked === 'reject'} onClick={() => answer('reject')}>
      Deny
    </Button>
  );
  const run = (
    <Button
      disabled={busy || !listed || changed}
      busy={busy && asked === 'approve'}
      title={changed ? 'Changed · open it first' : listed ? undefined : 'Reading the proposal'}
      onClick={() => answer('approve')}
      icon={listed?.kind === 'run' ? <Play /> : <Check />}
    >
      Allow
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

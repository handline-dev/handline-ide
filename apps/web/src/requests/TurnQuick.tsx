// A Requests row's answers: a proposal's Allow or Deny, a step-down offer's Yes or Not now, a warning's dismiss, or Later.
import { classify, sentence, useProposals, useUnstall, useWrite } from '@handline/app-data';
import type { PendingRequest } from '@handline/client';
import { laterKey, tomorrowAt9, turnKey } from '@handline/app-core';
import { Check, Play, RotateCw, Settings, X } from 'lucide-react';
import { openSettings } from '#src/settings/open.ts';
import { useState } from 'react';
import { useRowActions } from '#src/requests/RowMenu.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toast } from '#src/ui/toast.tsx';
import { useCluster } from '#src/connection/clusters.tsx';
import { goneKey, useGoneAlerts } from '#src/requests/gone.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** A proposal's Allow (Run for a command) or Deny; a step-down offer's Yes or Not now; a daemon warning's dismiss, kept by the daemon while its cause
 *  lasts; else a dismiss until tomorrow 09:00 (Later). An Allow names the subject proposal.list showed; one the daemon refuses as
 *  changed since stays off on this row, so a changed proposal is opened and read before it is allowed. */
export function TurnQuick({ p }: { p: PendingRequest }) {
  const act = useRowActions();
  const dismiss = useWrite('warning.dismiss');
  const cluster = useCluster();
  const { hide, show } = useGoneAlerts();
  if (p.source === 'proposal' && p.id) return <ProposalAnswers id={Number(p.id)} />;
  if (p.warning?.kind === 'review' && p.id) return <ReviewOffer id={p.id} warning={p.warning} />;
  if (p.source === 'machine' && p.id) {
    const id = p.id;
    const w = p.warning;
    // A stall's answer is Try again, a login's is Settings > Accounts; the other warnings are dismissed.
    if (w?.stall && w.agent) return <TryAgain agent={w.agent} />;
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
      onClick={() => void act.later([{ keys: [turnKey(p)], later }], tomorrowAt9(Date.now()))}
    >
      <X size={14} />
    </IconButton>
  );
}

/** A step-down offer's answer in place: Yes sets the offered level for its kind of work, Not now puts it off until 10 more looks. */
function ReviewOffer({ id, warning: w }: { id: string; warning: NonNullable<PendingRequest['warning']> }) {
  const set = useWrite('setting.set');
  const dismiss = useWrite('warning.dismiss');
  const busy = set.isPending || dismiss.isPending;
  const fail = (what: string) => (e: unknown) => toastFailed(`Did not ${what}`, e);
  if (!w.agent || !w.work || !w.level) return null;
  const answer = { agent: w.agent, key: `review.${w.work}`, value: w.level };
  return (
    <>
      <Button disabled={busy} busy={dismiss.isPending} onClick={() => dismiss.mutate({ id }, { onError: fail('put it off') })}>
        Not now
      </Button>
      <Button
        variant="primary"
        icon={<Check />}
        disabled={busy}
        busy={set.isPending}
        onClick={() => set.mutate(answer, { onError: fail('change it') })}
      >
        Yes
      </Button>
    </>
  );
}

/** A stalled agent's one action: clear the stall so the daemon starts it again; a refusal is a toast, since the row may be gone by then. */
function TryAgain({ agent }: { agent: string }) {
  const unstall = useUnstall(agent);
  const run = useAction();
  return (
    <IconButton
      label="Try again"
      disabled={run.busy}
      onClick={() => void run.go(() => unstall().catch((e: unknown) => toastFailed('Did not resume', e)))}
    >
      <RotateCw size={14} />
    </IconButton>
  );
}

/** A proposal's Deny and Allow (Run, with its play mark, for a command); `runFirst` puts Run before Deny, as under a command.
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
    decide.mutate(
      {
        proposal: id,
        decision,
        ...(decision === 'approve' && listed ? { subject: listed.subject } : {}),
        ...(decision === 'approve' && worktrees && Object.keys(worktrees).length ? { worktrees } : {}),
      },
      {
        onError: (e) => {
          const f = classify(e);
          if (f.kind === 'refused' && f.gate === 'proposal_changed') {
            setChanged(true);
            toast('The proposal changed since it was listed: open it and read it before you allow it.', { tone: 'warning' });
          } else if (refusalOnRow && f.kind === 'refused' && !f.gate) {
            // An apply that failed: the proposal is open again with the sentence as its error, drawn on the step it names.
          } else if (sentence(f)) toast(`Did not answer: ${sentence(f)}`, { tone: 'warning' });
        },
      },
    );
  };
  const deny = (
    <Button disabled={busy} busy={busy && asked === 'reject'} onClick={() => answer('reject')}>
      Deny
    </Button>
  );
  const run = (
    <Button
      variant="primary"
      disabled={busy || !listed || changed}
      busy={busy && asked === 'approve'}
      title={changed ? 'Changed since it was listed: open it to read it' : listed ? undefined : 'Reading the proposal'}
      onClick={() => answer('approve')}
      icon={listed?.kind === 'run' ? <Play /> : <Check />}
    >
      {listed?.kind === 'run' ? 'Run' : 'Allow'}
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

// A delete the daemon holds for a running turn: who it waits for, Stop now (proposal.apply_now) and Cancel (proposal.withdraw). The call
// that asked keeps waiting and gives the one result.
import type { Proposal } from '@handline/client';
import { unlessSettled, useNameOf, usePending, useRead, useWrite } from '@handline/app-data';
import { CircleStop, Hourglass } from 'lucide-react';
import { useEffect, useState } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** `agents`: whose running turn may hold the change; `stopText`: the button that ends those turns and applies it. */
export type Held = { agents: string[]; stopText: string };

/** The applying proposal this call holds while `busy`: one that waits only on `agents` and was not applying when the call began. */
export function useHeldChange(held: Held | undefined, busy: boolean) {
  const list = useRead('proposal.list', {}, { enabled: !!held, refetchMs: () => (busy && held ? 1000 : false) }).data?.proposals;
  const [before, setBefore] = useState<ReadonlySet<number>>(new Set());
  const applying = (list ?? []).filter((p) => p.state === 'applying');
  const proposal =
    held && busy
      ? applying.find((p) => !before.has(p.id) && !!p.waiting_on?.length && p.waiting_on.every((a) => held.agents.includes(a)))
      : undefined;
  /** `run`, noting first the changes already applying, so only one it holds is taken as its own. */
  const track = (run: () => Promise<unknown>) => () => {
    setBefore(new Set(applying.map((p) => p.id)));
    return run();
  };
  const unheld = useUnheld(!!held && busy && !proposal);
  return { proposal, track, unheld };
}

/** Whether a held call has found no hold for a while: the window may then be left, the call still waiting. */
export function useUnheld(looking: boolean) {
  const [late, setLate] = useState(false);
  useEffect(() => {
    const timer = looking ? setTimeout(() => setLate(true), 8000) : undefined;
    return () => {
      clearTimeout(timer);
      setLate(false);
    };
  }, [looking]);
  return looking && late;
}

export function HeldLine({ p }: { p: Proposal }) {
  const nameOf = useNameOf();
  const who = (p.waiting_on ?? []).map(nameOf);
  const turn = who.length === 1 ? 'its turn' : 'their turns';
  return (
    <p className="flex items-center gap-2 text-sm">
      <Hourglass size={14} className="shrink-0 text-warning-text" />
      Waiting for {who.join(', ')} to finish {turn}
    </p>
  );
}

/** Cancel takes the change back and closes; Stop now applies it, and the waiting call then answers and closes. */
export function HeldFooter({
  p,
  stopText,
  cancelText,
  close,
  onCancel,
}: {
  p: Proposal;
  stopText: string;
  cancelText: string;
  close: () => void;
  /** Called when Cancel is pressed, before the withdrawn call answers: a cancel the person chose is not a failure. */
  onCancel: () => void;
}) {
  const now = useWrite('proposal.apply_now');
  const back = useWrite('proposal.withdraw');
  const stopping = usePending('proposal.apply_now').some((w) => w.proposal === p.id);
  const cancelling = usePending('proposal.withdraw').some((w) => w.proposal === p.id);
  const lost = useLost();
  const failed = (e: unknown) => toastFailed('Not done', e);
  const takeBack = () => {
    onCancel();
    void back.mutateAsync({ proposal: p.id }).then(close, failed);
  };
  const applyNow = () => void now.mutateAsync({ proposal: p.id }).catch(unlessSettled).catch(failed);
  return (
    <>
      <Button busy={cancelling} disabled={stopping || lost} onClick={takeBack}>
        {cancelText}
      </Button>
      <Button variant="danger" icon={<CircleStop size={14} />} busy={stopping} disabled={cancelling || lost} onClick={applyNow}>
        {stopText}
      </Button>
    </>
  );
}

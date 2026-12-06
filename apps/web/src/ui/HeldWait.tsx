// A delete the daemon holds for a running turn: who it waits for, Stop now (proposal.apply_now) and Cancel (proposal.withdraw). The call
// that asked keeps waiting and gives the one result.
import type { Proposal } from '@handline/client';
import { useNameOf, useRead, useWrite, why } from '@handline/app-data';
import { CircleStop, Hourglass } from 'lucide-react';
import { useState } from 'react';
import { Button, useAction } from '#src/ui/Button.tsx';

/** `agents`: whose running turn may hold the change; `stopText`: the button that ends those turns and applies it. */
export type Held = { agents: string[]; stopText: string };

/** The applying proposal this call holds while `busy`: one that waits only on `agents` and was not applying when the call began. */
export function useHeldChange(held: Held | undefined, busy: boolean) {
  const list = useRead('proposal.list', {}, { enabled: !!held }).data?.proposals;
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
  return { proposal, track };
}

export function HeldLine({ p }: { p: Proposal }) {
  const nameOf = useNameOf();
  const who = (p.waiting_on ?? []).map(nameOf);
  const turn = who.length === 1 ? 'its turn' : 'their turns';
  return (
    <p className="flex items-center gap-2 text-sm">
      <Hourglass size={14} className="shrink-0 text-warning" />
      Waiting for {who.join(', ')} to finish {turn}
    </p>
  );
}

/** Cancel takes the change back and closes; Stop now applies it, and the waiting call then answers and closes. */
export function HeldFooter({ p, stopText, cancelText, close }: { p: Proposal; stopText: string; cancelText: string; close: () => void }) {
  const now = useWrite('proposal.apply_now');
  const back = useWrite('proposal.withdraw');
  const stop = useAction();
  const cancel = useAction();
  const error = stop.error ?? cancel.error;
  return (
    <>
      {!!error && (
        <p className="w-full text-sm text-danger" role="alert">
          {why(error)}
        </p>
      )}
      <Button
        busy={cancel.busy}
        disabled={stop.busy}
        onClick={() => void cancel.go(() => back.mutateAsync({ proposal: p.id })).then((ok) => ok && close())}
      >
        {cancelText}
      </Button>
      <Button
        variant="danger"
        icon={<CircleStop size={14} />}
        busy={stop.busy}
        disabled={cancel.busy}
        onClick={() => void stop.go(() => now.mutateAsync({ proposal: p.id }))}
      >
        {stopText}
      </Button>
    </>
  );
}

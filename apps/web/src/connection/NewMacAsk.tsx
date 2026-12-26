// "Is this your new Mac?" over whatever is open: a new Mac of the person's own account waits for their approval here; they compare the
// number and Approve, or say Not me.
import { useRead, useWrite } from '@handline/app-data';
import { Check, Laptop, X } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Ended } from '#src/ui/Ended.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

type Ask = { id: string; name: string; email: string; code?: string };

const SHOWN_FOR_MS = 1500;

// Asks this window answered: the list stops holding them as waiting, but their window stays to say how it ended.
const answered = new Set<string>();

/** After Approve here: the number gives way to a green check in the same window, and Done closes it as its fill runs out; the pointer
 * over the window holds the countdown. */
function Joined({ ask, close }: { ask: Ask; close: () => void }) {
  return (
    <ModalFrame
      title="New Mac"
      size="sm"
      onClose={close}
      footer={
        <Button variant="primary" icon={<Check />} onClick={close} className="relative overflow-hidden">
          <span aria-hidden className="joined-countdown absolute inset-y-0 left-0 bg-accent-fg/25" onAnimationEnd={close} />
          <span className="relative">Done</span>
        </Button>
      }
    >
      <div className="joined-window flex flex-col items-center gap-3 pb-4 text-center">
        <span className="joined-check grid size-16 place-items-center rounded-full bg-success text-accent-fg">
          <Check size={36} strokeWidth={3} />
        </span>
        <p className="text-base font-semibold">{ask.name} joined</p>
        <p className="text-sm text-muted">now</p>
      </div>
    </ModalFrame>
  );
}

function AskModal({ ask, close }: { ask: Ask; close: () => void }) {
  const decide = useWrite('device.ask_decide');
  const [done, setDone] = useState<{ approved: boolean; at: string } | null>(null);
  const answer = (approve: boolean) =>
    decide
      .mutateAsync({ ask: ask.id, approve })
      .then(() => {
        answered.add(ask.id);
        setDone({ approved: approve, at: new Date().toISOString() });
        if (!approve) setTimeout(close, SHOWN_FOR_MS);
      })
      .catch((e: unknown) => void toastFailed('Not answered', e));
  const pressed = decide.variables?.approve;
  if (done?.approved) return <Joined ask={ask} close={close} />;
  return (
    <ModalFrame
      title="Is this your new Mac?"
      size="sm"
      footer={
        done ? (
          <div className="ml-auto flex min-h-8 items-center">
            <Ended icon={X} said="Refused" at={done.at} />
          </div>
        ) : (
          <>
            <Button disabled={decide.isPending} busy={decide.isPending && pressed === false} onClick={() => void answer(false)}>
              Not me
            </Button>
            <Button
              variant="primary"
              icon={<Check />}
              disabled={decide.isPending}
              busy={decide.isPending && pressed === true}
              onClick={() => void answer(true)}
            >
              Approve
            </Button>
          </>
        )
      }
    >
      <div className="flex flex-col items-center gap-2 pb-4 text-center">
        <Laptop size={28} className="text-muted" />
        <span className="text-muted">
          {ask.name}, signed in as {ask.email}
        </span>
        <span className="font-medium tracking-widest tabular-nums">{ask.code?.replace(/^(\d{3})(\d+)$/, '$1 $2')}</span>
      </div>
    </ModalFrame>
  );
}

/** Opens the question for each Mac that waits, and takes it down once it is answered elsewhere or ends. */
export function NewMacAsk() {
  const asks = useRead('device.asks', {}).data?.asks;
  const open = useRef(new Map<string, AbortController>());
  useEffect(() => {
    if (!asks) return;
    const waiting = asks.filter((a) => a.state === 'waiting' && a.code);
    for (const a of waiting) {
      if (open.current.has(a.id)) continue;
      const stop = new AbortController();
      open.current.set(a.id, stop);
      void openModal<void>((close) => <AskModal ask={a} close={close} />, { dismissible: false, signal: stop.signal }).finally(() => {
        answered.delete(a.id);
        open.current.delete(a.id);
      });
    }
    for (const [id, stop] of open.current)
      if (!waiting.some((a) => a.id === id) && !answered.has(id)) {
        stop.abort();
        open.current.delete(id);
      }
  }, [asks]);
  return null;
}

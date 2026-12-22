// "Is this your new Mac?" over whatever is open: a new Mac of the person's own account waits for their approval here; they compare the
// number and Approve, or say Not me.
import { useRead, useWrite } from '@handline/app-data';
import { Check, Laptop } from 'lucide-react';
import { useEffect, useRef } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

type Ask = { id: string; name: string; email: string; code?: string };

function AskModal({ ask, close }: { ask: Ask; close: () => void }) {
  const decide = useWrite('device.ask_decide');
  const answer = (approve: boolean) =>
    decide
      .mutateAsync({ ask: ask.id, approve })
      .then(close)
      .catch((e: unknown) => void toastFailed('Not answered', e));
  const pressed = decide.variables?.approve;
  return (
    <ModalFrame
      title="Is this your new Mac?"
      size="sm"
      footer={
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
      }
    >
      <div className="flex flex-col items-center gap-2 pb-4 text-center">
        <Laptop size={28} className="text-muted" />
        <span className="text-muted">
          {ask.name}, signed in as {ask.email}
        </span>
        <span className="text-2xl font-medium tracking-widest tabular-nums">{ask.code?.replace(/^(\d{3})(\d+)$/, '$1 $2')}</span>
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
      void openModal<void>((close) => <AskModal ask={a} close={close} />, { dismissible: false, signal: stop.signal });
    }
    for (const [id, stop] of open.current)
      if (!waiting.some((a) => a.id === id)) {
        stop.abort();
        open.current.delete(id);
      }
  }, [asks]);
  return null;
}

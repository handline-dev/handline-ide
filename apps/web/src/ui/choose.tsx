// A modal of a few answers, each a call: the pressed button turns until the daemon answers, and a refusal stays in the modal in words.
import { why } from '@handline/app-data';
import { useState, type ReactNode } from 'react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { guarded } from '#src/ui/guard.ts';
import { type Close, ModalFrame, modalText, openModal } from '#src/ui/modal.tsx';

export type Choice<A> = { value: A; label: string; variant?: 'primary' | 'danger'; icon?: ReactNode; autoFocus?: boolean };

/** The answer whose call went through, or undefined for Cancel. */
export function choose<A>(o: { title: ReactNode; description?: ReactNode; choices: Choice<A>[]; run: (a: A) => Promise<unknown> }) {
  const g = guarded(o.run);
  return openModal<A>((close) => <Choose {...o} run={g.run!} close={close} />, g.options);
}

function Choose<A>({
  title,
  description,
  choices,
  run,
  close,
}: {
  title: ReactNode;
  description?: ReactNode;
  choices: Choice<A>[];
  run: (a: A) => Promise<unknown>;
  close: Close<A>;
}) {
  const call = useAction();
  const [pressed, setPressed] = useState<A | null>(null);
  const pick = (a: A) => {
    setPressed(a);
    void call.go(() => run(a)).then((ok) => ok && close(a));
  };
  return (
    <ModalFrame
      title={title}
      description={description}
      footer={
        <>
          <Button disabled={call.busy} onClick={() => close()}>
            {modalText.cancel}
          </Button>
          {choices.map((c) => (
            <Button
              key={c.label}
              {...(c.variant === 'primary' ? { variant: 'primary' as const, icon: c.icon ?? null } : { variant: c.variant, icon: c.icon })}
              autoFocus={c.autoFocus}
              busy={call.busy && pressed === c.value}
              disabled={call.busy && pressed !== c.value}
              onClick={() => pick(c.value)}
            >
              {c.label}
            </Button>
          ))}
        </>
      }
    >
      {!!call.error && (
        <p className="text-sm text-danger" role="alert">
          {why(call.error)}
        </p>
      )}
    </ModalFrame>
  );
}

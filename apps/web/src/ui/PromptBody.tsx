import { useKept } from '@handline/app-react';
import { Check } from 'lucide-react';
import type { KeyboardEvent, ReactNode, SubmitEvent } from 'react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { FailureCard } from '#src/ui/FailureCard.tsx';
import { useSelectWhen } from '#src/ui/guard.ts';
import { modalText, type Close } from '#src/ui/modal.tsx';

/** The text box of prompt(): the typed text kept, its button busy while its call runs, a refusal a card above the buttons. */
export function PromptBody({
  initial,
  placeholder,
  submitText,
  close,
  long,
  run,
  icon,
  check,
  shape = (typed) => typed,
}: {
  check?: (typed: string) => string | undefined;
  icon?: ReactNode;
  shape?: (typed: string) => string;
  initial: string;
  placeholder?: string;
  submitText: string;
  close: Close<string>;
  long: boolean;
  run?: (value: string) => Promise<unknown>;
}) {
  const [value, setValue] = useKept('prompt', initial);
  const call = useAction({ inline: true });
  const line = useSelectWhen<HTMLInputElement>(!long);
  const problem = value.trim() && value.trim() !== initial.trim() ? check?.(value) : undefined;
  const nothing = !value.trim() || value.trim() === initial.trim() || !!problem;
  const submit = () => {
    if (nothing) return;
    return run ? void call.go(() => run(value)).then((ok) => ok && close(value)) : close(value);
  };
  const type = (text: string) => {
    call.clear();
    setValue(text);
  };
  const box = 'rounded-md border border-border bg-bg px-2 text-sm text-fg outline-none placeholder:text-muted focus:border-accent';
  const submitNote = (ev: SubmitEvent<HTMLFormElement>) => {
    ev.preventDefault();
    submit();
  };
  const submitOnCmdEnter = (ev: KeyboardEvent<HTMLTextAreaElement>) => {
    if (ev.key !== 'Enter' || !(ev.metaKey || ev.ctrlKey) || ev.nativeEvent.isComposing) return;
    ev.preventDefault();
    submit();
  };
  return (
    <form className="flex flex-col gap-4" onSubmit={submitNote}>
      {long ? (
        <textarea
          autoFocus
          value={value}
          placeholder={placeholder}
          onChange={(ev) => type(ev.target.value)}
          onKeyDown={submitOnCmdEnter}
          className={`h-80 resize-none py-1.5 font-mono ${box}`}
        />
      ) : (
        <input
          autoFocus
          value={value}
          placeholder={placeholder}
          ref={line}
          onChange={(ev) => type(shape(ev.target.value))}
          aria-invalid={!!problem || undefined}
          className={`h-8 ${box}`}
        />
      )}
      {problem && <span className="-mt-3 text-xs text-danger">{problem}</span>}
      {call.error && <FailureCard failure={call.error} />}
      <div className="flex justify-end gap-2">
        <Button disabled={call.busy} onClick={() => close()}>
          {modalText.cancel}
        </Button>
        <Button type="submit" variant="primary" icon={icon ?? <Check />} disabled={nothing} busy={call.busy}>
          {submitText}
        </Button>
      </div>
    </form>
  );
}

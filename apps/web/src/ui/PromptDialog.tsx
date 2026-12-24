import { useId, type KeyboardEvent, type ReactNode, type SubmitEvent } from 'react';
import { Check } from 'lucide-react';
import { useKept } from '@handline/app-react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { useSelectWhen } from '#src/ui/guard.ts';
import { ModalFrame, type Close } from '#src/ui/modal.tsx';

/** The body of prompt(): one line or many, its submit in the frame's footer. */
export function PromptDialog({
  title,
  message,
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
  title: ReactNode;
  message?: ReactNode;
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
  const formId = useId();
  const problem = value.trim() && value.trim() !== initial.trim() ? check?.(value) : undefined;
  const nothing = !value.trim() || value.trim() === initial.trim() || !!problem;
  const type = (text: string) => {
    call.clear();
    setValue(text);
  };
  const submit = () => {
    if (nothing) return;
    return run ? void call.go(() => run(value)).then((ok) => ok && close(value)) : close(value);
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
    <ModalFrame
      title={title}
      description={message}
      size={long ? 'xl' : 'sm'}
      onClose={() => close()}
      error={call.error}
      footer={
        <Button form={formId} type="submit" variant="primary" icon={icon ?? <Check />} disabled={nothing} busy={call.busy}>
          {submitText}
        </Button>
      }
    >
      <form id={formId} onSubmit={submitNote}>
        {long ? (
          <textarea
            autoFocus
            value={value}
            placeholder={placeholder}
            onChange={(ev) => type(ev.target.value)}
            onKeyDown={submitOnCmdEnter}
            className={`h-80 w-full resize-none py-1.5 font-mono ${box}`}
          />
        ) : (
          <input
            autoFocus
            value={value}
            placeholder={placeholder}
            ref={line}
            onChange={(ev) => type(shape(ev.target.value))}
            aria-invalid={!!problem || undefined}
            className={`h-8 w-full ${box}`}
          />
        )}
        {problem && <span className="mt-1 block text-xs text-danger">{problem}</span>}
      </form>
    </ModalFrame>
  );
}

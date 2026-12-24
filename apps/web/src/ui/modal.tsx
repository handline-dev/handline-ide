import { Dialog } from '@base-ui/react/dialog';
import { listeners } from '#src/persist/store.ts';
import { ArrowLeft, Check, X } from 'lucide-react';
import { KeptScope, kept, useKept } from '@handline/app-react';
import { useRef, useSyncExternalStore, type ReactNode, type SubmitEvent, type KeyboardEvent, type RefObject } from 'react';
import { dismissesBy, useLayer } from '#src/ui/layers.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { DialogPopup, Scrim } from '#src/ui/Scrim.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { useNarrow } from '#src/ui/narrow.ts';
import { guarded, useSelectWhen } from '#src/ui/guard.ts';
import { HeldFooter, HeldLine, useHeldChange, type Held } from '#src/ui/HeldWait.tsx';

/** A modal is an entry of the closing stack that covers the window: nothing under it moves the window. Esc, Cmd-W and Back dismiss it;
 * one that must be answered stays. */
function Layer({
  open,
  dismiss,
  mustAnswer,
  root,
}: {
  open: boolean;
  dismiss: () => void;
  mustAnswer: boolean;
  root: RefObject<HTMLElement | null>;
}) {
  useLayer({ on: open, close: dismiss, mustAnswer, cover: 'still', root });
  return null;
}

/** Promise-based modals: `const ok = await confirm({ ... })`. openModal works from anywhere (a handler, a
 * plain function) - the store lives here, and one <ModalHost /> at the root draws it. */

export type Close<R> = (value?: R) => void;

export type ModalOptions = {
  /** Esc and backdrop click close it (resolving undefined). Default true. */
  dismissible?: boolean;
  /** Asked before a dismissal (Esc, backdrop, close() with no value); false keeps the modal open - an unsaved-changes guard. A close with a result skips it. */
  canClose?: () => boolean | Promise<boolean>;
  /** Aborting closes the modal from outside, resolving undefined. */
  signal?: AbortSignal;
  /** The scope to draw in, from pressedScope() taken when the control was pressed; a modal opened after an await names it, or it would take
   * whatever cluster was pressed meanwhile. */
  scope?: string;
};

type Entry = {
  id: number;
  node: ReactNode;
  /** The scope it was opened in (scopeModals). */
  scope: string;
  open: boolean;
  options: ModalOptions;
  resolve: (value: unknown) => void;
  /** Drops the abort listener once the modal is closed. */
  detach: () => void;
};

/** Default button text, in one place so a locale can replace it. */
export const modalText = { ok: 'Confirm', read: 'OK', cancel: 'Cancel', close: 'Close' };

/** Where a modal draws: the scope (a cluster) of the control last pressed, as scopeModals is told it, so its reads and writes go where
 * its opener's did. */
let pressed = '';
let wrap = (_scope: string, node: ReactNode): ReactNode => node;
export const pressedIn = (scope: string) => void (pressed = scope);
export const pressedScope = () => pressed;
export const scopeModals = (w: typeof wrap) => void (wrap = w);

let entries: Entry[] = [];
let nextId = 0;
const { emit, subscribe, count } = listeners();
const set = (next: Entry[]) => {
  entries = next;
  emit();
};
// Ids whose canClose is being asked: a second close meanwhile is ignored, so the guard shows once.
const guarding = new Set<number>();

async function close(id: number, value: unknown, { force = false } = {}) {
  const e = entries.find((x) => x.id === id);
  if (!e?.open || (guarding.has(id) && !force)) return;
  if (!force && value === undefined && e.options.canClose) {
    guarding.add(id);
    const ok = await Promise.resolve()
      .then(e.options.canClose)
      .finally(() => guarding.delete(id));
    if (!ok) return;
    if (!entries.find((x) => x.id === id)?.open) return; // closed another way while asking
  }
  e.detach();
  e.resolve(value);
  // The entry stays mounted, closed, until its exit motion ends (onOpenChangeComplete).
  set(entries.map((x) => (x.id === id ? { ...x, open: false } : x)));
}

/** Opens `render(close)` as a modal; resolves with the value passed to close, or undefined when dismissed. */
export function openModal<R>(render: (close: Close<R>) => ReactNode, options: ModalOptions = {}): Promise<R | undefined> {
  const id = ++nextId;
  if (count() === 0) console.error('openModal: no <ModalHost /> is mounted, so this modal never shows.');
  return new Promise((resolve) => {
    const node = render((value) => void close(id, value));
    const onAbort = () => void close(id, undefined, { force: true });
    options.signal?.addEventListener('abort', onAbort, { once: true });
    const detach = () => options.signal?.removeEventListener('abort', onAbort);
    set([...entries, { id, node, scope: options.scope ?? pressed, open: true, options, resolve: resolve as (v: unknown) => void, detach }]);
    if (options.signal?.aborted) onAbort();
  });
}

export function ModalHost() {
  const list = useSyncExternalStore(subscribe, () => entries);
  const narrow = useNarrow();
  return list.map((e) => <Shown key={e.id} e={e} narrow={narrow} />);
}

function Shown({ e, narrow }: { e: Entry; narrow: boolean }) {
  const root = useRef<HTMLDivElement>(null);
  const mustAnswer = e.options.dismissible === false;
  const dismiss = () => void close(e.id, undefined);
  // What its fields kept (useKept) goes as it closes.
  const gone = (open: boolean) => {
    if (!open) void [set(entries.filter((x) => x.id !== e.id)), kept.dropScope(`modal:${e.id}`)];
  };
  return (
    <Dialog.Root
      open={e.open}
      disablePointerDismissal={mustAnswer}
      onOpenChange={dismissesBy(() => !mustAnswer && dismiss())}
      onOpenChangeComplete={gone}
    >
      <Dialog.Portal>
        <Layer open={e.open} dismiss={dismiss} mustAnswer={mustAnswer} root={root} />
        <Scrim />
        <Centred narrow={narrow} viewport={root}>
          <KeptScope.Provider value={`modal:${e.id}`}>{wrap(e.scope, e.node)}</KeptScope.Provider>
        </Centred>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

function Centred({ narrow, viewport, children }: { narrow: boolean; viewport?: RefObject<HTMLDivElement | null>; children: ReactNode }) {
  return (
    <Dialog.Viewport ref={viewport} className={`fixed inset-0 z-50 flex items-center justify-center ${narrow ? '' : 'p-4'}`}>
      {children}
    </Dialog.Viewport>
  );
}

/** A modal open while it is mounted, answered only by its own buttons: for a page drawn before the app's ModalHost exists,
 * whose loading frame shows undimmed behind it. */
export function StandingModal({ children }: { children: ReactNode }) {
  const narrow = useNarrow();
  return (
    <Dialog.Root open disablePointerDismissal>
      <Dialog.Portal>
        <Centred narrow={narrow}>{children}</Centred>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

const widths = { sm: 'max-w-sm', md: 'max-w-md', lg: 'max-w-lg', xl: 'max-w-2xl', wide: 'max-w-5xl', window: 'h-112 max-w-xl' };

/** The one modal frame: title, optional description, body, footer actions, close button. */
export function ModalFrame({
  title,
  description,
  size = 'md',
  onClose,
  footer,
  children,
}: {
  title: ReactNode;
  description?: ReactNode;
  size?: keyof typeof widths;
  /** Shows the X; leave out for a modal that must be answered. */
  onClose?: () => void;
  footer?: ReactNode;
  children?: ReactNode;
}) {
  // The window size has more room around its content: it is read, not filled in.
  const roomy = size === 'window';
  const side = roomy ? 'px-7' : 'px-4';
  // On a phone-sized window every modal fills it.
  if (useNarrow())
    return (
      <DialogPopup className="flex size-full flex-col bg-bg text-fg outline-none transition-opacity duration-150 data-[ending-style]:opacity-0 data-[starting-style]:opacity-0">
        <div className="flex items-center gap-2 border-b border-border px-3 py-2.5">
          {onClose ? (
            <IconButton label={modalText.close} onClick={onClose}>
              <ArrowLeft size={16} />
            </IconButton>
          ) : (
            <span className="size-7" />
          )}
          <Dialog.Title className="min-w-0 flex-1 truncate text-center text-sm font-semibold">{title}</Dialog.Title>
          <span className="size-7" />
        </div>
        <ScrollFade className="scrollbar-auto min-h-0 flex-1 px-4 pt-3 pb-4 text-sm">
          {description && <Dialog.Description className="pb-3 text-sm text-muted">{description}</Dialog.Description>}
          {children}
        </ScrollFade>
        {footer && <div className="flex gap-2 border-t border-border p-4 [&>*]:flex-1 [&>*]:justify-center">{footer}</div>}
      </DialogPopup>
    );
  return (
    <DialogPopup
      className={`flex max-h-full w-full flex-col rounded-md border border-border bg-bg text-fg shadow-popover outline-none transition duration-150 data-[ending-style]:scale-95 data-[ending-style]:opacity-0 data-[starting-style]:scale-95 data-[starting-style]:opacity-0 ${widths[size]}`}
    >
      <div className={`flex items-start gap-2 ${side} ${roomy ? 'pt-6' : 'pt-4'}`}>
        <div className="flex flex-1 flex-col gap-1">
          <Dialog.Title className="text-base font-semibold">{title}</Dialog.Title>
          {description && <Dialog.Description className="text-sm text-muted">{description}</Dialog.Description>}
        </div>
        {onClose && (
          <IconButton label={modalText.close} onClick={onClose}>
            <X size={16} />
          </IconButton>
        )}
      </div>
      {/* The body scrolls with its bar showing, its padding inside it, so it scrolls to the frame's edge. */}
      {children && <ScrollFade className={`scrollbar-auto min-h-0 pt-3 text-sm ${side} ${footer ? '' : 'pb-4'}`}>{children}</ScrollFade>}
      {footer && <div className={`flex flex-wrap justify-end gap-2 ${roomy ? 'px-7 pt-7 pb-6' : 'p-4'}`}>{footer}</div>}
      {!footer && !children && <div className="h-4" />}
    </DialogPopup>
  );
}

export function confirm({
  title,
  message,
  confirmText = modalText.ok,
  cancelText = modalText.cancel,
  danger = false,
  icon,
  run,
  held,
}: {
  title: ReactNode;
  message?: ReactNode;
  confirmText?: string;
  /** Drawn before the confirm's word, as a delete's trash. */
  icon?: ReactNode;
  cancelText?: string;
  danger?: boolean;
  /** The call the confirm makes: the window stays, its button turning, until the daemon answers; a refusal stays in it. */
  run?: () => Promise<unknown>;
  /** The call may be held for running turns: the window then says for whom and offers Stop now and Cancel. */
  held?: Held;
}): Promise<boolean> {
  const g = guarded(run);
  return openModal<boolean>(
    (close) => <Confirm {...{ title, message, confirmText, cancelText, danger, icon, held, run: g.run }} close={close} />,
    g.options,
  ).then((v) => v === true);
}

function Confirm({
  title,
  message,
  confirmText,
  cancelText,
  danger,
  icon,
  run,
  held,
  close,
}: {
  title: ReactNode;
  message?: ReactNode;
  confirmText: string;
  cancelText: string;
  danger: boolean;
  icon?: ReactNode;
  run?: () => Promise<unknown>;
  held?: Held;
  close: Close<boolean>;
}) {
  const call = useAction();
  const wait = useHeldChange(held, call.busy);
  const yes = () => (run ? void call.go(wait.track(run)).then((ok) => ok && close(true)) : close(true));
  return (
    <ModalFrame
      title={title}
      description={message}
      size="sm"
      footer={
        held && wait.proposal ? (
          <HeldFooter p={wait.proposal} stopText={held.stopText} cancelText={cancelText} close={() => close(false)} />
        ) : (
          <>
            <Button disabled={call.busy && !wait.unheld} onClick={() => close(false)}>
              {cancelText}
            </Button>
            <Button
              {...(danger ? { variant: 'danger' as const, icon } : { variant: 'primary' as const, icon: icon ?? <Check /> })}
              autoFocus
              busy={call.busy}
              onClick={yes}
            >
              {confirmText}
            </Button>
          </>
        )
      }
    >
      {wait.proposal && <HeldLine p={wait.proposal} />}
    </ModalFrame>
  );
}

export function alert({
  title,
  message,
  okText = modalText.read,
}: {
  title: ReactNode;
  message?: ReactNode;
  okText?: string;
}): Promise<void> {
  return openModal<void>((close) => (
    <ModalFrame
      title={title}
      description={message}
      size="sm"
      footer={
        <Button variant="primary" icon={<Check />} autoFocus onClick={() => close()}>
          {okText}
        </Button>
      }
    />
  )).then(() => undefined);
}

function PromptBody({
  initial,
  placeholder,
  submitText,
  close,
  long,
  run,
  icon,
  shape = (typed) => typed,
}: {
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
  const call = useAction();
  const line = useSelectWhen<HTMLInputElement>(!long);
  const nothing = !value.trim() || value.trim() === initial.trim();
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
    <form className="flex flex-col gap-4" onSubmit={submitNote}>
      {long ? (
        <textarea
          autoFocus
          value={value}
          placeholder={placeholder}
          onChange={(ev) => setValue(ev.target.value)}
          onKeyDown={submitOnCmdEnter}
          className={`h-80 resize-none py-1.5 font-mono ${box}`}
        />
      ) : (
        <input
          autoFocus
          value={value}
          placeholder={placeholder}
          ref={line}
          onChange={(ev) => setValue(shape(ev.target.value))}
          className={`h-8 ${box}`}
        />
      )}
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

/** Resolves the text entered, or undefined when cancelled. */
export function prompt({
  title,
  message,
  initial = '',
  placeholder,
  submitText = modalText.ok,
  long = false,
  run,
  icon,
  shape,
}: {
  /** Drawn before the submit word, as confirm's. */
  icon?: ReactNode;
  /** What a one-line answer becomes as it is typed, so the box shows what will be kept. */
  shape?: (typed: string) => string;
  /** The call the answer makes: the button is busy while it runs, as confirm's; a refusal stays in the modal in words. */
  run?: (value: string) => Promise<unknown>;
  title: ReactNode;
  message?: ReactNode;
  initial?: string;
  placeholder?: string;
  submitText?: string;
  /** A text of many lines: a wide box where Enter is a new line and Cmd-Enter submits. */
  long?: boolean;
}): Promise<string | undefined> {
  const g = guarded(run);
  return openModal<string>(
    (close) => (
      <ModalFrame title={title} description={message} size={long ? 'xl' : 'sm'}>
        <PromptBody
          initial={initial}
          placeholder={placeholder}
          submitText={submitText}
          close={close}
          long={long}
          run={g.run}
          icon={icon}
          shape={shape}
        />
      </ModalFrame>
    ),
    g.options,
  );
}

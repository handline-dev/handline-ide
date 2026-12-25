import { AnimatePresence, motion } from 'framer-motion';
import { createStore, listeners } from '#src/persist/store.ts';
import { CircleAlert, Copy, Info, RotateCw, X } from 'lucide-react';
import { useEffect, useLayoutEffect, useRef, useSyncExternalStore, type ReactNode } from 'react';
import { useStore } from '@handline/app-react';
import { spring } from '#src/motion.ts';
import { copy } from '#src/ui/copy.ts';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { useRefs } from '#src/ui/refs.tsx';

/** Toasts: `toast('...')` from anywhere; one <ToastHost /> at the root draws them at the bottom center.
 * Each leaves by itself after `ms` (4s; null stays), by its X, by its `action`'s button, or by the function `toast` returns. */
type Tone = 'info' | 'warning';
type Action = { label: string; icon: ReactNode; run: () => void };
type Entry = { id: number; message: ReactNode; tone: Tone; action?: Action; icon?: ReactNode };

let entries: Entry[] = [];
let nextId = 0;
const { emit, subscribe } = listeners();
const set = (next: Entry[]) => {
  entries = next;
  emit();
};
const dismiss = (id: number) => set(entries.filter((e) => e.id !== id));

/** `icon` says what kind of news it is in place of the tone's. */
export function toast(
  message: ReactNode,
  { tone = 'info', ms = 4000, action, icon }: { tone?: Tone; ms?: number | null; action?: Action; icon?: ReactNode } = {},
) {
  const id = ++nextId;
  set([...entries, { id, message, tone, action, icon }]);
  if (ms !== null) setTimeout(() => dismiss(id), ms);
  return () => dismiss(id);
}

/** The toast's one line: a failure's gist, a success whole. */
const shownOf = (t: Entry, write: (text: string) => string): ReactNode => {
  if (typeof t.message !== 'string') return t.message;
  return t.tone === 'warning' ? gistOf(write(t.message)) : write(t.message);
};

/** The reason after the gist, for the window under Details. */
const restOf = (reason: string): string => {
  const at = reason.indexOf(': ');
  return at > 0 && at < 80 ? reason.slice(at + 2) : reason;
};

/** What did not happen: the words before the reason's first colon, else its first sentence. */
export const gistOf = (reason: string): string => {
  const cut = /^(?<gist>[^:]{3,80}):\s/.exec(reason)?.groups?.gist;
  return cut ?? /^[^.!?]*/.exec(reason)?.[0] ?? reason;
};

/** The whole reason of a failure, in a window it can be read and copied from. */
function showReason(reason: string) {
  void openModal<void>((close) => (
    <ModalFrame
      title={gistOf(reason)}
      onClose={() => close()}
      footer={
        <Button icon={<Copy />} onClick={() => void copy(reason, 'the reason')}>
          Copy
        </Button>
      }
    >
      <p className="break-words whitespace-pre-wrap select-text">{restOf(reason)}</p>
    </ModalFrame>
  ));
}

const icons: Record<Tone, ReactNode> = {
  info: <Info size={16} className="text-accent" />,
  warning: <CircleAlert size={16} className="text-warning-text" />,
};

/** How a toast's text writes <@key> as names: the host sits outside the connection, so the connected app hands it in (ToastNames). */
const namer = createStore<{ write: (text: string) => string }>({ write: (text) => text });

/** Inside the connection: lends the toasts the directory's names. */
export function ToastNames() {
  const refs = useRefs();
  useEffect(() => {
    namer.set({ write: refs });
    return () => namer.set({ write: (text) => text });
  }, [refs]);
  return null;
}

/** A field's own box: the field, widened to the card or bar around it (the first ancestors under 260 px tall). */
function boxOf(field: HTMLElement): DOMRect {
  let box = field;
  while (box.parentElement && box.parentElement.getBoundingClientRect().height < 260) box = box.parentElement;
  return box.getBoundingClientRect();
}

/** Puts the toasts the usual 40 px above the window's bottom, or just above a text field that sits in their place. */
function useLift(count: number) {
  const host = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (!count || !host.current) return;
    // Behind an open window the pane's fields are not in play: the toasts keep their usual place.
    const fieldsInPlay = !document.querySelector('[role="dialog"]');
    const middle = window.innerWidth / 2;
    const fields = [...document.querySelectorAll<HTMLElement>(fieldsInPlay ? 'textarea, [contenteditable="true"]' : 'none')].map((f) =>
      boxOf(f),
    );
    const under = fields.filter(
      (r) => r.width > 0 && r.left < middle + 288 && r.right > middle - 288 && r.bottom > window.innerHeight - 160,
    );
    const top = Math.min(...under.map((r) => r.top), Infinity);
    host.current.style.bottom = `${top === Infinity ? 40 : window.innerHeight - top + 8}px`;
  }, [count]);
  return host;
}

export function ToastHost() {
  const list = useSyncExternalStore(subscribe, () => entries);
  const host = useLift(list.length);
  const { write } = namer.useValue();
  return (
    <div
      role="status"
      aria-live="polite"
      ref={host}
      className="@container pointer-events-none fixed inset-x-0 bottom-10 z-60 mx-auto flex max-w-xl flex-col items-center gap-2"
    >
      <AnimatePresence initial={false}>
        {list.map((t) => {
          const failure = t.tone === 'warning' && typeof t.message === 'string';
          const showDetails = () => {
            dismiss(t.id);
            const reason = String(t.message);
            showReason(write(reason));
          };
          const runAction = () => {
            dismiss(t.id);
            t.action?.run();
          };
          return (
            <motion.div
              key={t.id}
              layout
              initial={{ opacity: 0, y: 12, scale: 0.97 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: 12 }}
              transition={spring}
              className={`pointer-events-auto flex w-fit max-w-full gap-2 rounded-lg border border-border bg-bg p-3 text-sm text-fg shadow-popover ${failure ? 'items-start' : 'items-center'}`}
            >
              <span className="shrink-0 py-0.5">{t.icon ?? icons[t.tone]}</span>
              {/* One line: a failure says only what did not happen; its whole reason is behind Details. */}
              <span
                className="min-w-0 flex-1 truncate py-0.5"
                title={!failure && typeof t.message === 'string' ? write(t.message) : undefined}
              >
                {shownOf(t, write)}
              </span>
              {failure && (
                <button
                  type="button"
                  className="flex shrink-0 items-center gap-1 py-0.5 font-medium text-accent hover:underline [&_svg]:size-3.5"
                  onClick={showDetails}
                >
                  Details
                </button>
              )}
              {t.action && (
                <button
                  type="button"
                  aria-label={t.action.label}
                  title={t.action.label}
                  className="flex shrink-0 items-center gap-1 font-medium text-accent hover:underline [&_svg]:size-3.5"
                  onClick={runAction}
                >
                  {t.action.icon}
                  <span className="hidden @md:inline">{t.action.label}</span>
                </button>
              )}
              <IconButton size="sm" label="Dismiss" onClick={() => dismiss(t.id)}>
                <X size={12} />
              </IconButton>
            </motion.div>
          );
        })}
      </AnimatePresence>
    </div>
  );
}

/** The store's notices as toasts: a failure stays, with Try again when it can be asked again; a result goes by itself. */
export function StoreToasts() {
  const store = useStore();
  useEffect(
    () =>
      store.onNotice((n) =>
        n.level === 'fail'
          ? toast(n.text, { tone: 'warning', ms: null, action: n.retry && { label: 'Try again', icon: <RotateCw />, run: n.retry } })
          : toast(n.text),
      ),
    [store],
  );
  return null;
}

import { AnimatePresence, motion } from 'framer-motion';
import { createStore, listeners } from '#src/persist/store.ts';
import { CircleAlert, Info, RotateCw, X } from 'lucide-react';
import { useEffect, useSyncExternalStore, type ReactNode } from 'react';
import { useStore } from '@handline/app-react';
import { spring } from '#src/motion.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useRefs } from '#src/ui/refs.tsx';

/** Toasts: `toast('...')` from anywhere; one <ToastHost /> at the root draws them at the bottom center.
 * Each leaves by itself after `ms` (4s; null stays), by its X, by its `action`'s button, or by the function `toast` returns. */
type Tone = 'info' | 'warning';
type Action = { label: string; icon: ReactNode; run: () => void };
type Entry = { id: number; message: ReactNode; tone: Tone; action?: Action };

let entries: Entry[] = [];
let nextId = 0;
const { emit, subscribe } = listeners();
const set = (next: Entry[]) => {
  entries = next;
  emit();
};
const dismiss = (id: number) => set(entries.filter((e) => e.id !== id));

export function toast(message: ReactNode, { tone = 'info', ms = 4000, action }: { tone?: Tone; ms?: number | null; action?: Action } = {}) {
  const id = ++nextId;
  set([...entries, { id, message, tone, action }]);
  if (ms !== null) setTimeout(() => dismiss(id), ms);
  return () => dismiss(id);
}

const icons: Record<Tone, ReactNode> = {
  info: <Info size={16} className="text-accent" />,
  warning: <CircleAlert size={16} className="text-warning" />,
};

/** How far in from the window's left and right toasts keep: a screen with its own panels over part of the window (Town's windows)
 *  centres them over what is left, clear of its corner controls. */
const clear = createStore({ left: 0, right: 0 });

/** Keeps toasts `left` and `right` pixels in from the window's sides while the calling screen is up. */
export function useToastClear(left: number, right: number) {
  useEffect(() => {
    clear.set({ left, right });
    return () => clear.set({ left: 0, right: 0 });
  }, [left, right]);
}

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

export function ToastHost() {
  const list = useSyncExternalStore(subscribe, () => entries);
  const { write } = namer.useValue();
  const { left, right } = clear.useValue();
  return (
    <div
      role="status"
      aria-live="polite"
      style={{ left, right }}
      className="@container pointer-events-none fixed bottom-10 z-50 mx-auto flex max-w-xl flex-col items-center gap-2"
    >
      <AnimatePresence initial={false}>
        {list.map((t) => {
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
              className="pointer-events-auto flex w-fit max-w-full items-start gap-2 rounded-lg border border-border bg-bg p-3 text-sm text-fg shadow-popover"
            >
              <span className="mt-0.5 shrink-0">{icons[t.tone]}</span>
              <span className="flex-1">{typeof t.message === 'string' ? write(t.message) : t.message}</span>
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

/** The store's notices as toasts: a failure stays, with Try again when it can be asked again; a result goes by itself. An unreachable
 * daemon before anything was read is said by the window drawn in the app's place (Connect), not again here. */
export function StoreToasts() {
  const store = useStore();
  useEffect(
    () =>
      store.onNotice((n) =>
        n.level === 'fail' && store.unreachable && store.served.size === 0
          ? undefined
          : n.level === 'fail'
            ? toast(n.text, { tone: 'warning', ms: null, action: n.retry && { label: 'Try again', icon: <RotateCw />, run: n.retry } })
            : toast(n.text),
      ),
    [store],
  );
  return null;
}

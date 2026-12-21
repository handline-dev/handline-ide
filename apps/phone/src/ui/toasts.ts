// What the app says in its one dark line above the bottom bar: an offer to undo, or a short notice. The newest replaces the one before.
export interface Toast {
  label: string;
  undo?: () => void;
}

let shown: Toast | null = null;
const listeners = new Set<() => void>();
const set = (t: Toast | null) => {
  shown = t;
  for (const fn of listeners) fn();
};

export const toasts = {
  subscribe: (fn: () => void) => {
    listeners.add(fn);
    return () => void listeners.delete(fn);
  },
  get: () => shown,
};

/** Shows `t`; the returned call takes it away if it still shows. */
export function show(t: Toast): () => void {
  set(t);
  return () => {
    if (shown === t) set(null);
  };
}

/** Takes a notice away, for what is told in another place; an offer to undo stays. */
export function hush(): void {
  if (!shown?.undo) set(null);
}

const NOTICE_MS = 5000;
export function notice(label: string): void {
  if (!label) return;
  setTimeout(show({ label }), NOTICE_MS);
}

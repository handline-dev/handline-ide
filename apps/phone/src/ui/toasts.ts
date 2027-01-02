// What the app says in its one dark line above the bottom bar: an offer to undo, or a short notice. The newest replaces the one before.
export interface Toast {
  /** Who the label is about, said before it: a long name is cut so that the label stays whole. */
  who?: string;
  label: string;
  /** An end that holds already, said with a check before it. */
  check?: boolean;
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

/** Shows `label`, after `who` it is about, with Undo, which takes the offer away and runs `undo`; the returned call takes it away unpressed. */
export function offerUndo({ who, label, undo }: Pick<Toast, 'who' | 'label'> & { undo: () => void }): () => void {
  const close = show({
    who,
    label,
    undo: () => {
      close();
      undo();
    },
  });
  return close;
}

/** Takes a notice away, for what is told in another place; an offer to undo stays. */
export function hush(): void {
  if (!shown?.undo) set(null);
}

const NOTICE_MS = 5000;
export function notice(label: string, { check = false }: { check?: boolean } = {}): void {
  if (!label) return;
  setTimeout(show({ label, ...(check && { check }) }), NOTICE_MS);
}

// useKept: a value a person sets on a screen, kept in memory under the scope it is drawn in (KeptScope: a tab's view, or a container's
// name) so leaving and coming back finds it. `persist` also writes it to the app's storage (setKeptStorage) to outlive a reload;
// `secret` never leaves memory and goes with its view's last tab (sweepKept).
import { createContext, useContext, useState } from 'react';
import { keptStore } from '#src/keptStore.ts';

/** The scope a kept value is held in: a tab's view, or a name a container without a tab gives. */
export const KeptScope = createContext<string | null>(null);

export type KeptStorage = { read<T>(name: string, fallback: T): T; write<T>(name: string, value: T | undefined): void };
export type KeptOptions = { persist?: true; secret?: never } | { secret: true; persist?: never };

export const kept = keptStore();
let storage: KeptStorage | null = null;

/** Where `persist` values go; the app sets it once. */
export const setKeptStorage = (s: KeptStorage | null) => void (storage = s);
/** Drops each secret whose view no tab shows: `live` holds the tab ids and what each tab opens. */
export const sweepKept = (live: ReadonlySet<string>) => kept.sweep(live);

/** A persisted value is stored by its name alone, which names it across the app, so a reload finds it whatever scope draws it. */
const stored = (name: string) => `kept/${name}`;

/** useState kept under the scope it is drawn in; the third item clears it (on save, Cancel or Discard) back to `fallback`. */
export function useKept<T>(name: string, fallback: T, options: KeptOptions = {}) {
  const key = `${useContext(KeptScope) ?? '-'}/${name}`;
  const secret = options.secret === true;
  const persist = options.persist === true && !secret;
  const held = () => (kept.has(key) ? kept.get<T>(key)! : persist && storage ? storage.read(stored(name), fallback) : fallback);
  const [value, setValue] = useState<T>(held);
  // Another key on the same component (another row or agent) shows what that key holds, never this one's draft.
  const [was, setWas] = useState(key);
  if (was !== key) {
    setWas(key);
    setValue(held());
  }
  const set = (next: T | ((v: T) => T)) =>
    setValue((v) => {
      const n = typeof next === 'function' ? (next as (v: T) => T)(v) : next;
      kept.set(key, n, { secret });
      if (persist) storage?.write(stored(name), n);
      return n;
    });
  const clear = () => {
    kept.drop(key);
    if (persist) storage?.write(stored(name), undefined);
    setValue(fallback);
  };
  return [value, set, clear] as const;
}

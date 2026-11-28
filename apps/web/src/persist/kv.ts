// Small values kept per browser (localStorage), for state that should outlive a reload: drafts, folds, layouts. Each value lives under
// `web:<name>` as JSON; a value that cannot be read (blocked storage, a value from another shape) reads as the fallback, and a write that
// cannot be made is dropped, so the app runs the same without storage. Bulky things (files) go in files.ts.
import { useState } from 'react';

const at = (name: string) => `web:${name}`;

export function read<T>(name: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(at(name));
    return raw == null ? fallback : (JSON.parse(raw) as T);
  } catch {
    return fallback;
  }
}

/** Writes `value`; undefined removes it. */
export function write<T>(name: string, value: T | undefined) {
  try {
    if (value === undefined) localStorage.removeItem(at(name));
    else localStorage.setItem(at(name), JSON.stringify(value));
  } catch {
    /* blocked or full storage: the value lives until the page closes */
  }
}

/** The names of the kept values that start with `prefix`. */
export function names(prefix: string): string[] {
  try {
    return Object.keys(localStorage)
      .filter((k) => k.startsWith(at(prefix)))
      .map((k) => k.slice(at('').length));
  } catch {
    return [];
  }
}

/** useState kept under `name`: read once, written on each change; `keep` is the part of the value that is saved, the rest living only
 *  while the page is up. */
export function usePersisted<T>(name: string, fallback: T, keep: (v: T) => T = (v) => v) {
  const [value, setValue] = useState<T>(() => keep(read(name, fallback)));
  const set = (next: T | ((v: T) => T)) =>
    setValue((v) => {
      const n = typeof next === 'function' ? (next as (v: T) => T)(v) : next;
      if (n === v) return v;
      write(name, keep(n));
      return n;
    });
  return [value, set] as const;
}

import { useSyncExternalStore } from 'react';

/** One value every screen of the app shares: `get`, `set`, and `useValue` to draw it. */
export function sharedValue<T>(initial: T) {
  let value = initial;
  const subs = new Set<() => void>();
  const get = () => value;
  const subscribe = (f: () => void) => {
    subs.add(f);
    return () => void subs.delete(f);
  };
  return {
    get,
    set: (next: T) => {
      value = next;
      subs.forEach((f) => f());
    },
    useValue: () => useSyncExternalStore(subscribe, get),
  };
}

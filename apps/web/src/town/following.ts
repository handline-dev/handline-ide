// Whom the office's view follows: set by the film recorder through `window.townFollow`, read by the office, which points its view at that person.
import { useSyncExternalStore } from 'react';

let key: string | null = null;
const all = new Set<() => void>();

/** The person the view follows, by key; null while it follows nobody. */
export const following = {
  get: () => key,
  set: (next: string | null) => {
    if (next === key) return;
    key = next;
    all.forEach((l) => l());
  },
  subscribe: (l: () => void) => {
    all.add(l);
    return () => void all.delete(l);
  },
};

export const useFollowing = () => useSyncExternalStore(following.subscribe, following.get);

// No control on the screen: the homepage film's recorder picks the person the camera follows.
if (typeof window !== 'undefined') (window as unknown as { townFollow: typeof following.set }).townFollow = following.set;

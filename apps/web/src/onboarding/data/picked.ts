// What the project step picked, for the last step to make; kept for this window's life.
import { createStore } from '#src/persist/store.ts';

/** A folder on this Mac, a repository to copy, or an empty start under its name. */
export type Picked = { kind: 'folder'; path: string; name: string } | { kind: 'clone'; url: string } | { kind: 'empty'; name: string };

const picked = createStore<Picked | null>(null);
export const setPicked = picked.set;
export const usePicked = picked.useValue;

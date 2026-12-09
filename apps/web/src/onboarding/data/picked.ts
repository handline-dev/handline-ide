// What the project step picked, for the last step to make; kept in this browser, so a closed window comes back to the same pick.
import { read, write } from '#src/persist/kv.ts';
import { createStore } from '#src/persist/store.ts';

/** A folder on this Mac, a repository to copy, or an empty start under its name. */
export type Picked = { kind: 'folder'; path: string; name: string } | { kind: 'clone'; url: string } | { kind: 'empty'; name: string };

const NAME = 'onboarding-picked';
const picked = createStore<Picked | null>(read<Picked | null>(NAME, null));
export const setPicked = (p: Picked | null) => {
  write(NAME, p ?? undefined);
  picked.set(p);
};
export const usePicked = picked.useValue;

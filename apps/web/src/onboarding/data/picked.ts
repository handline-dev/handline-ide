// What the project step picked, for the last step to make; kept in this browser, so a closed window comes back to the same pick.
import { read, write } from '#src/persist/kv.ts';
import { createStore } from '#src/persist/store.ts';

/** A folder ticked on the project step, and the worktree setup its Setup tick confirmed, to save once it is added. */
export type PickedFolder = { path: string; name: string; setup?: { script: string; copy: string[] } };
/** Folders on this Mac (the first is the workspace's own), a repository to copy, or an empty start under its name. */
export type Picked = { kind: 'folder'; folders: PickedFolder[] } | { kind: 'clone'; url: string } | { kind: 'empty'; name: string };

const NAME = 'onboarding-picks';
const picked = createStore<Picked | null>(read<Picked | null>(NAME, null));
export const setPicked = (p: Picked | null) => {
  write(NAME, p ?? undefined);
  picked.set(p);
};
export const usePicked = picked.useValue;

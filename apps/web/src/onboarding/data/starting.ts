// The first workspace being made from the last step: kept outside the modal, so Later or a closed modal neither drops its first task
// nor lets Start make a second one; a clone already made is kept for a retry.
import { createStore } from '#src/persist/store.ts';

/** `operation` is null while its repository is copied and its making is asked for. */
export type Start = { operation: string | null; task: string };

const starting = createStore<Start | null>(null);
export const setStarting = starting.set;
export const useStarting = starting.useValue;

const cloned = new Map<string, string>();
/** The folder a repository was copied to, once copied. */
export const clonedPath = (url: string) => cloned.get(url);
export const keepCloned = (url: string, path: string) => void cloned.set(url, path);

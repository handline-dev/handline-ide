// Changing a workspace's groups (groups.change) and taking a change back: those of one workspace go one after another.
import { useWrite } from '#src/write.ts';

const queueOf = (workspace: string) => `groups:${workspace}`;

/** Changes `workspace`'s groups, shown at once and put back, with the reason, if the daemon refuses. A group just made has an id below zero
 *  until the daemon has answered; a change may name it by that one. */
export const useGroupChange = (workspace: string) => useWrite('groups.change', queueOf(workspace));

/** Takes back a change of `workspace`'s groups (a row of groups.changes), after the changes on their way. */
export const useGroupUndo = (workspace: string) => useWrite('groups.undo', queueOf(workspace));

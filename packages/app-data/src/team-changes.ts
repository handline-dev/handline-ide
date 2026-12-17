// Changing a workspace's teams (teams.change) and taking a change back: those of one workspace go one after another.
import { useWrite } from '#src/write.ts';

const queueOf = (workspace: string) => `teams:${workspace}`;

/** Changes `workspace`'s teams, shown at once and put back, with the reason, if the daemon refuses. A team just made has an id below zero
 *  until the daemon has answered; a change may name it by that one. */
export const useTeamChange = (workspace: string) => useWrite('teams.change', queueOf(workspace));

/** Takes back a change of `workspace`'s teams (a row of teams.changes), after the changes on their way. */
export const useTeamUndo = (workspace: string) => useWrite('teams.undo', queueOf(workspace));

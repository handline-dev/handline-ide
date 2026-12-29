type Blocker = { kind: string; all?: boolean };

/** A machine no agent could start on is not turned on. */
export const blocksTurnOn = (blockers: readonly Blocker[]): boolean => blockers.some((b) => b.all);

/** What ends without anyone's doing: its CPU limit, a workspace on its way to another machine, commits waiting to be copied. */
export const passesByItself = (b: Blocker): boolean => b.kind === 'load' || b.kind === 'moving' || b.kind === 'copy';

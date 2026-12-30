type Blocker = { kind: string };

/** What ends without anyone's doing: its CPU limit, a workspace on its way to another machine, commits waiting to be copied. */
export const passesByItself = (b: Blocker): boolean => b.kind === 'load' || b.kind === 'moving' || b.kind === 'copy';

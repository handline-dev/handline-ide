// An agent's "Open in" menu on the desktop app: the apps the shell can open its folder in, and whether that folder is on this Mac. Pure.

export type OpenInApp = 'vscode' | 'terminal' | 'claude';

/** The menu's words for each app, in the menu's order. */
export const OPEN_IN_APPS: readonly { app: OpenInApp; label: string }[] = [
  { app: 'vscode', label: 'VS Code' },
  { app: 'terminal', label: 'Terminal' },
  { app: 'claude', label: 'Claude Code session' },
];

/** Whether an agent's folder is on this Mac, where the shell can open it: with the daemon here (`daemonHere`), the agents of the
 *  daemon's machine; on a lent Mac (`device`), those of its own node (`nodes`, `agentNode`: where the agent's last session opened);
 *  on any other paired device, none. */
export function folderIsHere(a: {
  daemonHere: boolean;
  device: string | undefined;
  nodes: readonly { id: string; self: boolean; device?: string | null }[];
  agentNode: string | null | undefined;
}): boolean {
  if (a.daemonHere || !a.device) {
    const self = a.nodes.find((n) => n.self);
    return !a.agentNode || !self || a.agentNode === self.id;
  }
  const mine = a.nodes.find((n) => !n.self && n.device === a.device);
  return !!mine && a.agentNode === mine.id;
}

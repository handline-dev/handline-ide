// The master as the page knows it: the machines kept from node.status, the master's name for "Can't reach the master", and
// making this Mac the master of a joined cluster (the desktop shell's promoteCluster).
import { useRead } from '@handline/app-data';
import type { Node } from '@handline/client';
import { Crown } from 'lucide-react';
import { createContext, useContext, useEffect } from 'react';
import { useCluster, useJoined } from '#src/connection/clusters.tsx';
import { shell } from '#src/shell.ts';
import { Refused } from '#src/ui/toastFailed.ts';
import { useShellDaemonValue } from '#src/shell-values.ts';
import { confirmAt } from '#src/ui/confirmAt.tsx';

/** The master last joined: its name ('' before one was), and whether the owner has more than one machine. */
export const MasterName = createContext({ name: '', several: false });

/** Hands node.status to `seen` whenever it changes, so the kept machines follow it. */
export function KeepMachines({ seen }: { seen: (s: { master: { id: string; number: number }; nodes: Node[] }) => void }) {
  const status = useRead('node.status', {}).data;
  useEffect(() => {
    if (status) seen(status);
  }, [status, seen]);
  return null;
}

/** Makes this Mac the master of joined cluster `id`: its engine takes the board over (node.promote); the page follows by itself once
 * the new master answers. */
export async function promoteHere(id: string) {
  const promote = shell()?.promoteCluster;
  if (!promote) throw new Error('Only the desktop app can make this Mac the main computer.');
  const r = await promote(id);
  if (!r.ok) throw new Refused(r.message);
}

/** A device's Make master, asked once. */
export function confirmMakeMaster(anchor: HTMLElement, name: string, run: () => Promise<unknown>) {
  void confirmAt(anchor, {
    title: `Make ${name} the main computer?`,
    message: `Board moves to ${name} · brief pause`,
    confirmText: 'Make main',
    icon: <Crown />,
    run,
  });
}

export const useMasterName = () => useContext(MasterName);

/** "Can't reach" whom, for the daemon the subtree reads: a joined cluster, the master of several machines, or this Mac's own service. */
export function useUnreachableWords(): string {
  const { name, several } = useMasterName();
  const cluster = useCluster();
  const joined = useJoined().find((j) => j.id === cluster);
  const starting = useShellDaemonValue()?.state === 'starting';
  if (joined) return `Can't reach ${joined.name}`;
  if (several) return name ? `Can't reach the main computer, ${name}` : "Can't reach the main computer";
  return starting ? 'Starting Handline…' : "Can't reach Handline";
}

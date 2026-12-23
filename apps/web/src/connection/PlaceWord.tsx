// Where something is: a cluster's or a machine's icon and name, in the sidebar's small muted look.
import { useRead } from '@handline/app-data';
import { useThisDevice } from '@handline/app-react';
import { Laptop, type LucideIcon } from 'lucide-react';
import { useCluster } from '#src/connection/clusters.tsx';
import { daemonHere } from '#src/connection/daemon.ts';

/** An icon and a name; `warn` draws it in the warning colour. The icon goes first where there is no room. */
export function PlaceWord({
  icon: Icon,
  name,
  warn = false,
  className = '',
  iconClass = '',
}: {
  icon: LucideIcon;
  name: string;
  warn?: boolean;
  className?: string;
  iconClass?: string;
}) {
  return (
    <span className={`flex min-w-0 shrink items-center gap-1 text-xs ${warn ? 'text-warning-text' : 'text-muted'} ${className}`}>
      <Icon size={12} className={`shrink-0 ${iconClass}`} />
      <span className="truncate">{name}</span>
    </span>
  );
}

/** The board's machines by node id, and whether it has more than one (one machine names none). */
export function useMachines() {
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const byId = new Map(nodes.map((n) => [n.id, n]));
  const device = useThisDevice();
  return {
    many: nodes.length > 1,
    name: (id: string) => byId.get(id)?.name ?? 'another device',
    // A joined app reaches the master as a paired device: its own machine is the node of its device, not the daemon's.
    self: (id: string) => (device ? byId.get(id)?.device === device : !!byId.get(id)?.self),
  };
}

/** A machine of the board: its name, and "this Mac" on the one the app runs on. */
export function MachineWord({ id }: { id: string }) {
  const m = useMachines();
  return <PlaceWord icon={Laptop} name={m.self(id) ? `${m.name(id)} · this Mac` : m.name(id)} />;
}

/** The machines of a row, each labelled, only when the board has more than one. */
export function MachinesOf({ ids, lead }: { ids: readonly string[]; lead?: string }) {
  const m = useMachines();
  if (!m.many || !ids.length) return null;
  return (
    <span className="flex min-w-0 flex-wrap items-center gap-x-1.5 text-xs text-muted">
      {lead && <span className="shrink-0">{lead}</span>}
      {ids.map((id, i) => (
        <span key={id} className="flex shrink-0 items-center gap-1.5">
          {i > 0 && <span aria-hidden>·</span>}
          <MachineWord id={id} />
        </span>
      ))}
    </span>
  );
}

/** Whether the app runs on the machine of the daemon it reads: the page's own board, served on this Mac. */
export function useOnMaster(): boolean {
  return useCluster() === '' && daemonHere;
}

/** The daemon's machine: "this Mac" when the app runs on it, else its name; `inline` in a sentence, `title` at a line's start. */
export function useMasterWord(): { inline: string; title: string } {
  const self = useRead('node.status', {}).data?.nodes.find((n) => n.self);
  const name = self?.name ?? 'The main computer';
  return useOnMaster() ? { inline: 'this Mac', title: 'This Mac' } : { inline: name, title: name };
}

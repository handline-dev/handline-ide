// The name step's machine: a quiet button with the machine's name, its menu the machines a project may be made on.
import { ChevronDown, Laptop } from 'lucide-react';
import { useDevices } from '#src/settings/data/devices.ts';
import { MachineItem, pickable } from '#src/settings/MachineItem.tsx';
import { Menu } from '#src/ui/Menu.tsx';

/** The machines to pick from and the one picked: `picked` (a node id) when it is still online, else the master. */
export function useMachines(picked: string | null) {
  const rows = pickable(useDevices().rows);
  const at = rows.find((r) => r.node?.id === picked) ?? rows[0] ?? null;
  const here = rows.find((r) => r.here)?.node?.id ?? null;
  return { rows, at, here };
}

export function MachinePick({
  machines,
  pick,
  disabled,
}: {
  machines: ReturnType<typeof useMachines>;
  pick: (node: string) => void;
  disabled: boolean;
}) {
  const { rows, at } = machines;
  if (rows.length < 2 || !at) return null;
  return (
    <Menu
      align="end"
      trigger={
        <button
          type="button"
          disabled={disabled}
          className="flex shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-xs text-muted hover:bg-hover/30 hover:text-fg disabled:opacity-50"
        >
          <Laptop size={14} className="shrink-0" />
          {at.name}
          <ChevronDown size={12} className="shrink-0" />
        </button>
      }
    >
      {rows.map((r) => (
        <MachineItem key={r.id} r={r} checked={r === at} onClick={() => pick(r.node?.id ?? r.id)} />
      ))}
    </Menu>
  );
}

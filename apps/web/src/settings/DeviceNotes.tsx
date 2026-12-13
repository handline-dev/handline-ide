// A device page's blockers with their fix, and the workspaces kept on it.
import { useRead } from '@handline/app-data';
import { TriangleAlert } from 'lucide-react';
import { Block } from '#src/settings/Meter.tsx';
import { MachineLogin } from '#src/usage/MachineLogin.tsx';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { WorkspaceMark } from '#src/workspace/WorkspaceMark.tsx';

export function Blockers({ row }: { row: DeviceRow }) {
  return row.blockers.map((b) => (
    <div key={b.kind} className="flex items-center gap-2 text-sm">
      <TriangleAlert size={14} className="shrink-0 text-warning" />
      <span className="flex-1">{b.text}</span>
      {b.kind === 'login' && row.mine && <MachineLogin node={row.node?.id} here={row.here} />}
    </div>
  ));
}

export function WorkspacesHere({ row }: { row: DeviceRow }) {
  const id = row.node?.id;
  const here = useRead('workspaces.list', {}).data?.workspaces.filter((w) => !!id && w.machine === id) ?? [];
  if (here.length === 0) return null;
  return (
    <Block title="Workspaces">
      {here.map((w) => (
        <div key={w.key} className="flex min-w-0 items-center gap-2 text-sm">
          <WorkspaceMark ws={w.key} name={w.name} />
          <span className="truncate">{w.name}</span>
        </div>
      ))}
    </Block>
  );
}

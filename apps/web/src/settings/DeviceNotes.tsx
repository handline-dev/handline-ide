// A device page's blockers with their fix.
import { TriangleAlert } from 'lucide-react';
import { MachineLogin } from '#src/usage/MachineLogin.tsx';
import type { DeviceRow } from '#src/settings/data/devices.ts';

export function Blockers({ row }: { row: DeviceRow }) {
  return row.blockers.map((b) => (
    <div key={b.kind} className="flex items-center gap-2 text-sm">
      <TriangleAlert size={14} className="shrink-0 text-warning" />
      <span className="flex-1">{b.text}</span>
      {b.kind === 'login' && row.mine && <MachineLogin node={row.node?.id} here={row.here} />}
    </div>
  ));
}

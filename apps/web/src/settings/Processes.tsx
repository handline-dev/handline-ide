// What an unfolded row of a device's page lists: its heaviest running processes, the full command on hover.
import { processView } from '@handline/app-core/devices';
import type { Proc } from '#src/settings/data/load.ts';
import { UseFigures } from '#src/settings/UseFigures.tsx';
import { END } from '#src/settings/DeviceLine.tsx';

const SHOWN = 8;

export function Processes({ of }: { of: readonly Proc[] }) {
  return (
    <ul className="flex flex-col pb-2 text-sm">
      {of.length === 0 && <li className="flex h-7 items-center pl-6 text-muted">Nothing running</li>}
      {of.slice(0, SHOWN).map((p) => (
        <li key={p.pid} className="flex h-7 items-center gap-3 pl-6">
          <span title={p.command} className="min-w-0 flex-1 truncate font-mono text-xs text-muted">
            {processView.commandName(p.command)}
          </span>
          <UseFigures use={p} />
          <span className={END} />
        </li>
      ))}
    </ul>
  );
}

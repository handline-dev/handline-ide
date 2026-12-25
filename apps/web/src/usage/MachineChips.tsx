// The machines an account is logged in on, as small chips that each open that device's page.
import { Laptop } from 'lucide-react';
import type { MouseEvent } from 'react';
import { useMachines } from '#src/connection/PlaceWord.tsx';
import { openSettings } from '#src/settings/open.ts';

export function MachineChips({ ids, bare }: { ids: readonly string[]; bare?: boolean }) {
  const m = useMachines();
  if (!m.many || !ids.length) return null;
  const go = (e: MouseEvent, id: string) => {
    e.stopPropagation();
    openSettings({ section: 'devices', device: id });
  };
  const chips = (
    <>
      {ids.map((id) => (
        <button
          key={id}
          type="button"
          onClick={(e) => go(e, id)}
          className="flex max-w-32 items-center gap-1 rounded bg-hover px-1.5 text-xs leading-5 text-muted hover:text-fg"
        >
          <Laptop size={12} className="shrink-0" />
          <span className="truncate">{m.name(id)}</span>
        </button>
      ))}
    </>
  );
  return bare ? chips : <span className="mt-1 flex min-w-0 flex-wrap items-center gap-1">{chips}</span>;
}

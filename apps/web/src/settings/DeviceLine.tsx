// One line of a device's page: a name, then what it takes of the device. With `fold` a press on the name unfolds what is under it.
import type { ReactNode } from 'react';
import type { Use } from '#src/settings/data/deviceAgents.ts';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { FoldChevron } from '#src/ui/FoldChevron.tsx';
import { Bar } from '#src/ui/Meter.tsx';
import { UseFigures } from '#src/settings/UseFigures.tsx';

/** A bar is amber once it takes more than this share of the device. */
const HEAVY_PCT = 25;
/** The column after the figures, where an agent's Stop stands: every line keeps it, so the figures line up. */
export const END = 'flex min-w-12 shrink-0 justify-end';

export function DeviceLine({
  children,
  use,
  read,
  fold,
  end,
  prefix,
  compact,
  responsive,
  className = '',
}: {
  children: ReactNode;
  use: Use | undefined;
  /** Whether what runs here is read: without it the line is a name. */
  read: boolean;
  fold?: { open: boolean; toggle: () => void };
  end?: ReactNode;
  prefix?: ReactNode;
  compact?: boolean;
  responsive?: boolean;
  className?: string;
}) {
  const keep = useKeepPlace(fold?.open);
  const name = 'flex h-full min-w-0 flex-1 items-center gap-2 text-left';
  return (
    <div className={`group flex h-9 items-center gap-3 text-sm ${className}`}>
      {prefix}
      {fold ? (
        <button {...keep} type="button" aria-expanded={fold.open} onClick={fold.toggle} className={name}>
          {children}
          <FoldChevron open={fold.open} />
        </button>
      ) : (
        <span className={name}>{children}</span>
      )}
      {read && !compact && (
        <>
          <span className={`${responsive ? 'hidden @lg:flex' : 'flex'} w-32 shrink-0`}>
            <Bar pct={use?.cpu_pct ?? 0} tone={(use?.cpu_pct ?? 0) > HEAVY_PCT ? 'warn' : 'ok'} />
          </span>
          <UseFigures use={use} />
        </>
      )}
      {(read || end) && <span className={compact ? 'flex min-w-0 shrink justify-end' : END}>{end}</span>}
    </div>
  );
}

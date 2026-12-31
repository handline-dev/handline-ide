// Says a device takes other people's work, wherever it is named; nothing on one that does not, or with only one device.
import { Users } from 'lucide-react';
import type { ReactNode } from 'react';
import { useDevices } from '#src/settings/data/devices.ts';

type Look = {
  className?: string;
  /** Drawn before the mark, and only with it. */
  before?: ReactNode;
  /** The icon alone, its word said to a screen reader: where there is no room for it. */
  iconOnly?: boolean;
};

export function SharedMark({ node, className = '', before, iconOnly }: Look & { node: string | undefined }) {
  const { rows } = useDevices();
  if (rows.length < 2 || !rows.find((r) => r.node?.id === node)?.node?.shared) return null;
  return (
    <>
      {before}
      <span className={`flex shrink-0 items-center gap-1 text-muted ${className}`}>
        <Users size={14} aria-hidden={!iconOnly} aria-label={iconOnly ? 'Shared' : undefined} />
        {!iconOnly && 'Shared'}
      </span>
    </>
  );
}

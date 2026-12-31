// The asks to share a device waiting on an owner, at the top of Your turn.
import { useNameOf, useRead } from '@handline/app-data';
import { agoOrDate } from '@handline/app-core/shared';
import { Laptop } from 'lucide-react';

export const useShareAsks = () => useRead('device.share_asks', {}).data?.asks ?? [];

export function ShareAskRows({ chosen, pick }: { chosen: string | null; pick: (device: string) => void }) {
  const asks = useShareAsks();
  const nameOf = useNameOf();
  return asks.map((a) => (
    <button
      key={a.device}
      type="button"
      data-enter-row
      onClick={() => pick(a.device)}
      className={`flex w-full flex-col gap-0.5 border-b border-border px-2 py-3 text-left ${chosen === a.device ? 'bg-selected' : 'hover:bg-hover/30'}`}
    >
      <span className="flex items-center gap-2">
        <Laptop size={14} className="shrink-0 text-waiting" />
        <span className="min-w-0 truncate font-medium text-fg">{`Share ${a.name}`}</span>
        <span className="ml-auto shrink-0 pl-3 text-xs text-muted tabular-nums">{agoOrDate(a.at)}</span>
      </span>
      <span className="truncate pl-6 text-muted">
        <span className="text-fg">{nameOf(a.person).split(' ')[0]}</span> · Approve?
      </span>
    </button>
  ));
}

// The box that picks a row of Requests in select mode, for the rows that are not a TurnLine (open requests, finished ones).
import { pickGroup, type Picked } from '@handline/app-core/requests';
import { useEffect, type MouseEvent } from 'react';
import { usePick } from '#src/requests/RowMenu.tsx';
import { toast } from '#src/ui/toast.tsx';

/** Whether another kind is picked: this row dims, it cannot join that pick. */
export function useApart(row: Picked): boolean {
  const first = usePick()?.picked.values().next().value;
  return !!first && pickGroup(first) !== pickGroup(row);
}

/** The row's box, drawn only in select mode. Every row registers, so a Shift-click finds the rows between two. */
export function RowBox({ row, label, className = '' }: { row: Picked; label: string; className?: string }) {
  const pick = usePick();
  const listed = pick?.listed;
  const apart = useApart(row);
  useEffect(() => {
    if (!listed) return;
    listed.set(row.key, row);
    return () => void listed.delete(row.key);
  }, [listed, row.key]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!pick?.selecting) return null;
  const click = (e: MouseEvent<HTMLInputElement>) => {
    if (apart) return void toast('One kind at a time', { tone: 'warning' });
    if (e.shiftKey) return pick.range(row);
    pick.toggle(row);
  };
  return (
    <input
      type="checkbox"
      aria-label={`Pick ${label}`}
      checked={pick.picked.has(row.key)}
      onChange={() => undefined}
      onClick={click}
      className={`size-4 shrink-0 accent-accent ${className}`}
    />
  );
}

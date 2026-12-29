// The bottom bar's mark that this Mac is limited; a click opens the guide on how to lift it.
import { Info } from 'lucide-react';
import { useState, type RefObject } from 'react';
import { useLimit } from '#src/sidebar/limit.ts';
import { LimitGuide } from '#src/sidebar/LimitGuide.tsx';
import { Popover } from '#src/ui/Popover.tsx';

export function LimitMark({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const limit = useLimit();
  const [open, setOpen] = useState(false);
  if (!limit) return null;
  const held = limit.relayed || limit.capped;
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button type="button" title={limit.mark} className="flex min-w-0 shrink">
          <span className={`flex h-5 min-w-0 items-center gap-1.5 rounded px-1.5 ${held ? 'bg-selected font-medium text-fg' : ''}`}>
            <span className="truncate">{limit.mark}</span>
            <Info size={13} className="shrink-0" />
          </span>
        </button>
      }
    >
      <LimitGuide limit={limit} close={() => setOpen(false)} />
    </Popover>
  );
}

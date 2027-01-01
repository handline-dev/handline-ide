import { Server } from 'lucide-react';
import { useState, type RefObject } from 'react';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { RunningShort } from '#src/usage/Running.tsx';
import { useRunning } from '#src/usage/runningData.tsx';

export function ServersButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const [open, setOpen] = useState(false);
  const data = useRunning();
  // eslint-disable-next-line no-restricted-syntax -- the popover opens the Running page as a tab
  const openTab = useOpenTab();
  if (!data.things.length) return null;
  const word = `${data.things.length} running`;
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button type="button" aria-label={word} title={word} className="flex h-5 shrink-0 items-center gap-1 tabular-nums">
          <Server size={14} />
          <span>
            {data.things.length}
            <span className="hidden @[38.5rem]:inline"> running</span>
          </span>
        </button>
      }
    >
      <RunningShort
        data={data}
        close={() => setOpen(false)}
        open={() => {
          openTab('running');
          setOpen(false);
        }}
      />
    </Popover>
  );
}

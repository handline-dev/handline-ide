// The status bar's load: an icon that opens what this machine's agents use now, under their workspaces.
import { Activity } from 'lucide-react';
import { useState, type RefObject } from 'react';
import { LoadList } from '#src/sidebar/LoadList.tsx';
import { Popover } from '#src/ui/Popover.tsx';

export function LoadButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const [open, setOpen] = useState(false);
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button
          type="button"
          aria-label="What each agent uses"
          title="CPU and memory by agent"
          className="flex h-5 items-center justify-center"
        >
          <Activity size={14} />
        </button>
      }
    >
      {open && <LoadList close={() => setOpen(false)} />}
    </Popover>
  );
}

// The bottom bar's IDE | Town switch: the mode on now, by its icon and word; a click opens the two modes.
import { Building2, Check, CodeXml } from 'lucide-react';
import { useState, type ReactNode, type RefObject } from 'react';
import { setAppMode, useAppMode, type AppMode } from '#src/layout/appMode.ts';
import { Popover } from '#src/ui/Popover.tsx';

const MODES: { mode: AppMode; label: string; icon: ReactNode }[] = [
  { mode: 'ide', label: 'IDE', icon: <CodeXml size={14} /> },
  { mode: 'town', label: 'Town', icon: <Building2 size={14} /> },
];

export function ModeSwitch({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const now = useAppMode();
  const [open, setOpen] = useState(false);
  const on = MODES.find((m) => m.mode === now)!;
  return (
    <Popover
      side="top"
      align="start"
      corner={bar}
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button type="button" aria-label={`Mode: ${on.label}`} className="flex shrink-0 items-center gap-1 hover:text-fg">
          {on.icon}
          {on.label}
        </button>
      }
    >
      <div role="menu" className="flex w-56 flex-col gap-0.5">
        {MODES.map((m) => {
          const switchMode = () => {
            setAppMode(m.mode);
            setOpen(false);
          };
          return (
            <button
              key={m.mode}
              type="button"
              role="menuitemradio"
              aria-checked={m.mode === now}
              onClick={switchMode}
              className={`flex items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm text-fg ${m.mode === now ? 'bg-selected' : 'hover:bg-hover/30'}`}
            >
              {m.icon}
              <span className="flex-1">{m.label}</span>
              {m.mode === now && <Check size={14} />}
            </button>
          );
        })}
      </div>
    </Popover>
  );
}

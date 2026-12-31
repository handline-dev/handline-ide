// The bottom bar's IDE | Town switch: both modes always shown, the one on now selected; none before the first-start pick.
import { Building2, CodeXml } from 'lucide-react';
import type { ReactNode } from 'react';
import { setAppMode, useAppMode, type AppMode } from '#src/layout/appMode.ts';
import { useFirstRunOpen } from '#src/onboarding/data/firstRun.ts';

const MODES: { mode: AppMode; label: string; icon: ReactNode }[] = [
  { mode: 'ide', label: 'IDE', icon: <CodeXml size={14} /> },
  { mode: 'town', label: 'Town', icon: <Building2 size={14} /> },
];

export function ModeSwitch() {
  const now = useAppMode();
  if (useFirstRunOpen()) return null;
  return (
    <div role="group" aria-label="Mode" className="flex shrink-0 items-center">
      {MODES.map((m) => (
        <button
          key={m.mode}
          type="button"
          aria-pressed={m.mode === now}
          title={m.label}
          aria-label={m.label}
          onClick={() => setAppMode(m.mode)}
          className={`flex items-center gap-1 rounded px-1.5 py-0.5 ${m.mode === now ? 'bg-selected text-fg' : 'hover:text-fg'}`}
        >
          {m.icon}
          <span className="hidden @[38.5rem]:inline">{m.label}</span>
        </button>
      ))}
    </div>
  );
}

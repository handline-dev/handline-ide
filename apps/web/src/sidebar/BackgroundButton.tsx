// The status bar's Background: the windows closed while an agent holds them, which go on out of sight; a row opens one again, its × ends it.
import { useNameOf } from '@handline/app-data';
import { AppWindow, Globe, X } from 'lucide-react';
import { useState, useSyncExternalStore, type RefObject } from 'react';
import { webOf } from '#src/layout/kinds.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { webAgents } from '#src/tools/webAgents.ts';
import { closeAway, webAsked } from '#src/tools/webPages.tsx';
import { useWebTitles } from '#src/tools/webTitles.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Popover } from '#src/ui/Popover.tsx';

export function BackgroundButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const [open, setOpen] = useState(false);
  const away = useSyncExternalStore(webAgents.subscribe, webAgents.get).away;
  const titles = useWebTitles();
  const nameOf = useNameOf();
  // eslint-disable-next-line no-restricted-syntax -- a background page opens again under its own tab id, which useOpenable cannot pass
  const openTab = useOpenTab();
  if (!away.length) return null;
  const reopen = (tab: string) => {
    const url = webAsked(tab);
    if (url) openTab(webOf(url), 'side', { id: tab });
    setOpen(false);
  };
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
          aria-label={`Background: ${away.length}`}
          title="Background"
          className="flex h-5 items-center gap-1 tabular-nums"
        >
          <AppWindow size={14} />
          {away.length}
        </button>
      }
    >
      <div className="flex w-80 flex-col gap-1">
        <p className="px-2 pb-1 text-xs font-medium text-muted">Background</p>
        {away.map((a) => (
          <div key={a.tab} className="flex items-center gap-1 rounded-md hover:bg-hover/30">
            <button
              type="button"
              onClick={() => reopen(a.tab)}
              className="flex min-w-0 flex-1 items-center gap-2 px-2 py-1.5 text-left text-sm"
            >
              <Globe size={14} className="shrink-0 text-muted" />
              <span className="truncate text-fg">{titles[a.tab]?.title || hostOf(webAsked(a.tab)) || 'Page'}</span>
              <span className="shrink-0 text-xs text-muted">{nameOf(a.agent)}</span>
            </button>
            <IconButton label="Close page" title="Close page" onClick={() => closeAway(a.tab)}>
              <X size={14} />
            </IconButton>
          </div>
        ))}
      </div>
    </Popover>
  );
}

/** The host of an address, '' when it has none (a data: page). */
const hostOf = (url: string | null): string => {
  try {
    return url ? new URL(url).host : '';
  } catch {
    return '';
  }
};

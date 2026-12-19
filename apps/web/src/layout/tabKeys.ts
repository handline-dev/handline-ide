import { isShortcut } from '@handline/app-core/shared';
import { MAC } from '#src/ui/keys.ts';
import { useKeydown } from '#src/ui/shortcut.ts';
import { covered } from '#src/ui/layers.tsx';
// The keys that move between a pane's tabs, as browsers and editors have them. Pure: the key and the pane give the tab to show.

type Key = Pick<KeyboardEvent, 'key' | 'code' | 'ctrlKey' | 'metaKey' | 'altKey' | 'shiftKey'>;

/** The tab a key goes to, or null: next/previous round the ends, Cmd/Ctrl+1-8 by place, 9 the last. */
export function tabKeyTarget(e: Key, pane: { tabs: { id: string }[]; active: string }, { mac = MAC } = {}): string | null {
  const i = tabIndex({ e, count: pane.tabs.length, at: pane.tabs.findIndex((t) => t.id === pane.active), mac });
  return i === null ? null : (pane.tabs[i]?.id ?? null);
}

const PLACES = ['tab.1', 'tab.2', 'tab.3', 'tab.4', 'tab.5', 'tab.6', 'tab.7', 'tab.8'] as const;

function tabIndex({ e, count, at, mac }: { e: Key; count: number; at: number; mac: boolean }): number | null {
  if (count < 1) return null;
  const step = (by: number) => (at + by + count) % count;
  if (isShortcut('tab.next', e, { mac })) return step(1);
  if (isShortcut('tab.prev', e, { mac })) return step(-1);
  if (isShortcut('tab.last', e, { mac })) return count - 1;
  const n = PLACES.findIndex((id) => isShortcut(id, e, { mac }));
  return n >= 0 && n < count ? n : null;
}

/** Moves the pane's tab on a tab key, caught before a box or a terminal sees it; not behind a dialog. */
export function useTabKeys(
  getPane: () => { id: string; tabs: { id: string }[]; active: string },
  select: (pane: string, tab: string) => void,
  on = true,
) {
  useKeydown(
    (e) => {
      const p = getPane();
      const tab = tabKeyTarget(e, p);
      if (!tab || covered()) return;
      e.preventDefault();
      e.stopPropagation();
      select(p.id, tab);
    },
    { on, capture: true },
  );
}

/** Close, by the table; off a Mac a terminal's Ctrl+W deletes a word, so there it is Ctrl+Shift+W, a declared field override. */
export function isCloseChord(e: KeyboardEvent): boolean {
  const inTerminal = e.target instanceof HTMLElement && !!e.target.closest('.xterm');
  return isShortcut(inTerminal && !MAC ? 'terminal.close' : 'app.close', e);
}

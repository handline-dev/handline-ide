import { letterOf, onlyMods } from '@handline/app-core/shared';
import { MAC, primaryMod } from '#src/ui/keys.ts';
// The keys that move between a pane's tabs, as browsers and editors have them. Pure: the key and the pane give the tab to show.
import { useEffect } from 'react';

type Key = Pick<KeyboardEvent, 'key' | 'code' | 'ctrlKey' | 'metaKey' | 'altKey' | 'shiftKey'>;

/** The tab a key goes to, or null: next/previous round the ends, Cmd/Ctrl+1-8 by place, 9 the last. */
export function tabKeyTarget(e: Key, pane: { tabs: { id: string }[]; active: string }, { mac = MAC } = {}): string | null {
  const i = tabIndex({ e, count: pane.tabs.length, at: pane.tabs.findIndex((t) => t.id === pane.active), mac });
  return i === null ? null : (pane.tabs[i]?.id ?? null);
}

function tabIndex({ e, count, at, mac }: { e: Key; count: number; at: number; mac: boolean }): number | null {
  if (count < 1 || e.altKey) return null;
  const step = (by: number) => (at + by + count) % count;
  if (e.key === 'Tab' && e.ctrlKey && !e.metaKey) return step(e.shiftKey ? -1 : 1);
  const page = e.key === 'PageDown' || e.key === 'PageUp';
  if (page && onlyMods(e, { ctrl: true })) return step(e.key === 'PageDown' ? 1 : -1);
  const bracket = e.code === 'BracketRight' || e.code === 'BracketLeft';
  if (mac && bracket && onlyMods(e, { meta: true, shift: true })) return step(e.code === 'BracketRight' ? 1 : -1);
  const mod = primaryMod(e, mac);
  if (mod && !e.shiftKey && /^[1-9]$/.test(e.key)) {
    const n = Number(e.key);
    return n === 9 ? count - 1 : n <= count ? n - 1 : null;
  }
  return null;
}

/** Moves the pane's tab on a tab key, caught before a box or a terminal sees it; not behind a dialog. */
export function useTabKeys(
  getPane: () => { id: string; tabs: { id: string }[]; active: string },
  select: (pane: string, tab: string) => void,
  on = true,
) {
  useEffect(() => {
    if (!on) return;
    const step = (e: KeyboardEvent) => {
      const p = getPane();
      const tab = tabKeyTarget(e, p);
      if (!tab || document.querySelector('[role="dialog"], [role="alertdialog"]')) return;
      e.preventDefault();
      e.stopPropagation();
      select(p.id, tab);
    };
    addEventListener('keydown', step, { capture: true });
    return () => removeEventListener('keydown', step, { capture: true });
  });
}

/** Cmd+W on a Mac, Ctrl+W elsewhere; in a terminal there Ctrl+W deletes a word, so it is Ctrl+Shift+W. */
export function isCloseChord(e: KeyboardEvent): boolean {
  if (letterOf(e) !== 'w' || e.altKey) return false;
  if (MAC) return e.metaKey && !e.ctrlKey && !e.shiftKey;
  const inTerminal = e.target instanceof HTMLElement && !!e.target.closest('.xterm');
  return e.ctrlKey && !e.metaKey && e.shiftKey === inTerminal;
}
/** Cmd+Shift+T on a Mac, Ctrl+Shift+T elsewhere: Reopen Closed Tab. */
export const isReopenChord = (e: KeyboardEvent) => letterOf(e) === 't' && e.shiftKey && !e.altKey && primaryMod(e);

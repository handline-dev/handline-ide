// Holding Cmd (Ctrl off a Mac) alone for a moment shows the keys: on the focused window's controls, at its foot, and the other windows'
// numbers. Letting go, any other key, a press or leaving the app hides them.
import { useSyncExternalStore } from 'react';
import { MAC } from '#src/ui/keys.ts';
import { typing } from '#src/ui/shortcut.ts';
import { HOME, WINDOW } from '#src/ui/windows.ts';

const HOLD_MS = 500;
const MOD = MAC ? 'Meta' : 'Control';

let shown = false;
let typed = false;
let home = false;
let timer: ReturnType<typeof setTimeout> | undefined;
const heard = new Set<() => void>();

const show = (on: boolean) => {
  clearTimeout(timer);
  if (shown === on) return;
  shown = on;
  typed = on && typing(document.activeElement);
  home = on && !!document.activeElement?.closest(`[${WINDOW}="${HOME}"]`);
  for (const f of heard) f();
};
const hide = () => show(false);
const down = (e: KeyboardEvent) => {
  // Off a Mac a held Ctrl repeats: the hold goes on.
  if (e.key === MOD && e.repeat) return;
  hide();
  const alone = !e.altKey && !e.shiftKey && (MAC ? !e.ctrlKey : !e.metaKey);
  if (e.key === MOD && alone) timer = setTimeout(() => show(true), HOLD_MS);
};

function subscribe(f: () => void) {
  if (!heard.size) {
    addEventListener('keydown', down, { capture: true });
    addEventListener('keyup', hide, { capture: true });
    addEventListener('pointerdown', hide, { capture: true });
    addEventListener('blur', hide);
  }
  heard.add(f);
  return () => {
    heard.delete(f);
    if (heard.size) return;
    hide();
    removeEventListener('keydown', down, { capture: true });
    removeEventListener('keyup', hide, { capture: true });
    removeEventListener('pointerdown', hide, { capture: true });
    removeEventListener('blur', hide);
  };
}

/** Whether the keys are shown now. */
export const useKeyHints = () => useSyncExternalStore(subscribe, () => shown);
/** Whether they are shown while a text field has the focus, which types plain letters. */
export const useHintsTyping = () => useSyncExternalStore(subscribe, () => typed);
/** Whether they are shown while the sidebar or the town's picture has the keys: no pane's keys act then. */
export const useHintsHome = () => useSyncExternalStore(subscribe, () => home);
